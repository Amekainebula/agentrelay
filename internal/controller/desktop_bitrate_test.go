package controller

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestStreamFrameBudgetBounds(t *testing.T) {
	if got := streamFrameBudget(0, 24, true); got != 0 {
		t.Fatalf("target=0 expected 0, got %d", got)
	}
	for _, kbps := range []int{300, 500, 750, 1000, 2000, 6000, 20000} {
		for _, fps := range []int{10, 15, 24, 30, 60} {
			kf := streamFrameBudget(kbps, fps, true)
			nkf := streamFrameBudget(kbps, fps, false)
			if kf <= 0 || kf > 1400<<10 {
				t.Fatalf("kbps=%d fps=%d kf=%d out of protocol cap", kbps, fps, kf)
			}
			if nkf <= 0 || nkf > 1400<<10 {
				t.Fatalf("kbps=%d fps=%d nkf=%d out of protocol cap", kbps, fps, nkf)
			}
			if kf < nkf {
				t.Fatalf("kbps=%d fps=%d kf=%d < nkf=%d", kbps, fps, kf, nkf)
			}
		}
	}
	// Verify low-bitrate cold-start burst reduction compared to 320 KiB flat floor
	if got := streamFrameBudget(300, 24, true); got > 128<<10 {
		t.Fatalf("300kbps kf budget too high: %d", got)
	}
	if got := streamFrameBudget(500, 24, true); got > 140<<10 {
		t.Fatalf("500kbps kf budget too high: %d", got)
	}
	// Verify 1000 kbps retains >= 205 KiB so 1920x1080 static photo (~201 KiB) fits natively
	if got := streamFrameBudget(1000, 24, true); got < 205<<10 {
		t.Fatalf("1000kbps kf budget too low for native 1080p photo: %d", got)
	}
}

func TestBitratePacerColdStartStaticHudVsHeavyIncremental(t *testing.T) {
	// 1. Static text + small HUD updates (~160 kbps < 300 kbps) after an 85 KB cold-start keyframe:
	//    Real bytes ARE accounted in debt & 5s window, yet controller MUST NOT falsely downscale width!
	var p desktopBitratePacer
	var effQ, effW atomic.Int32
	cfg := DesktopStreamConfig{MaxWidth: 1280, Quality: 70, FPS: 24, MaxBitrateKbps: 300}
	effQ.Store(int32(cfg.Quality))
	effW.Store(int32(cfg.MaxWidth))

	t0 := time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC)
	p.reset(1, t0)
	// Frame 1: encoder-downscaled keyframe 998x561 (85 KB) -> controller adopts 998 (cause="encoder")
	p.onFrame(t0.Add(200*time.Millisecond), 1, cfg, 85000, 998, false, false, &effQ, &effW)
	if effW.Load() != 998 || p.currentWidthCause() != "encoder" {
		t.Fatalf("expected adopted encoder width 998, got w=%d cause=%s", effW.Load(), p.currentWidthCause())
	}
	// Verify real keyframe bytes entered debt
	if gap := p.hardPacingGap(t0.Add(250*time.Millisecond), 1, cfg.MaxBitrateKbps); gap <= 500*time.Millisecond {
		t.Fatalf("expected real KF debt pacing, got %v", gap)
	}
	// Follow with 10s of 10 Hz 2 KB HUD incremental updates (~160 kbps < 300 kbps)
	for i := 1; i <= 100; i++ {
		at := t0.Add(1200*time.Millisecond + time.Duration(i)*100*time.Millisecond)
		p.onFrame(at, 1, cfg, 2000, 998, false, true, &effQ, &effW)
	}
	if effW.Load() != 998 {
		t.Fatalf("static+HUD falsely shrank width from 998 to %d (cause=%s)", effW.Load(), p.currentWidthCause())
	}

	// 2. Heavy sustained incremental/scroll traffic (450 kbps > 300 kbps) MUST NOT be exempted:
	//    controller MUST drop quality and width to obey 300 kbps!
	tHeavy := t0.Add(12 * time.Second)
	for i := 1; i <= 40; i++ {
		at := tHeavy.Add(time.Duration(i) * 200 * time.Millisecond) // 5 Hz x 11.5 KB = 460 kbps
		p.onFrame(at, 1, cfg, 11500, int(effW.Load()), false, true, &effQ, &effW)
	}
	if effQ.Load() != 35 || effW.Load() >= 998 || p.currentWidthCause() != "controller" {
		t.Fatalf("heavy incremental traffic escaped bitrate adaptation: q=%d w=%d cause=%s", effQ.Load(), effW.Load(), p.currentWidthCause())
	}
}

func TestBitratePacerIdleDrainAndConfigReset(t *testing.T) {
	var p desktopBitratePacer
	var effQ, effW atomic.Int32
	cfg := DesktopStreamConfig{MaxWidth: 1280, Quality: 70, FPS: 24, MaxBitrateKbps: 500}
	effQ.Store(int32(cfg.Quality))
	effW.Store(int32(cfg.MaxWidth))

	t0 := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	p.reset(1, t0)

	// Cold-start keyframe (120 KB at 500 kbps) creates pacing debt.
	resv := p.reserve(t0, 1, cfg.MaxBitrateKbps, true, streamFrameBudget(500, 24, true))
	if resv <= 0 {
		t.Fatalf("expected positive reservation")
	}
	if gap := p.hardPacingGap(t0.Add(10*time.Millisecond), 1, cfg.MaxBitrateKbps); gap <= 0 {
		t.Fatalf("expected hard pacing gap while KF in-flight, got %v", gap)
	}
	p.release(1, resv)
	p.onFrame(t0.Add(80*time.Millisecond), 1, cfg, 120000, 1280, false, false, &effQ, &effW)

	// Immediately after big frame, hard pacing gap must be active (> 500ms, <= 1200ms).
	gapAfterKF := p.hardPacingGap(t0.Add(85*time.Millisecond), 1, cfg.MaxBitrateKbps)
	if gapAfterKF < 500*time.Millisecond || gapAfterKF > maxPacingGap {
		t.Fatalf("unexpected gapAfterKF=%v", gapAfterKF)
	}

	// Single cold-start keyframe MUST NOT downscale static effMaxWidth or effQuality.
	if effW.Load() != 1280 || effQ.Load() != 70 {
		t.Fatalf("single KF prematurely degraded quality/width: q=%d w=%d", effQ.Load(), effW.Load())
	}

	// Idle for 2.5s with Unchanged frames: debt MUST drain to <= 0 so recovery is instant!
	for i := 1; i <= 10; i++ {
		p.onFrame(t0.Add(time.Duration(i)*250*time.Millisecond), 1, cfg, 0, 1280, true, false, &effQ, &effW)
	}
	if gapIdle := p.hardPacingGap(t0.Add(2600*time.Millisecond), 1, cfg.MaxBitrateKbps); gapIdle != 0 {
		t.Fatalf("expected 0 pacing gap after idle drain, got %v", gapIdle)
	}

	// Config switch to gen=2 MUST wipe stale debt/reservation and ignore stale gen=1 completions!
	p.onFrame(t0.Add(2700*time.Millisecond), 1, cfg, 90000, 778, false, false, &effQ, &effW)
	oldResv := p.reserve(t0.Add(2710*time.Millisecond), 1, cfg.MaxBitrateKbps, false, 24<<10)
	p.reset(2, t0.Add(2720*time.Millisecond))
	effQ.Store(80)
	effW.Store(1920)

	// Stale gen=1 release & onFrame must be completely ignored.
	p.release(1, oldResv)
	p.onFrame(t0.Add(2730*time.Millisecond), 1, cfg, 200000, 480, false, false, &effQ, &effW)
	if effW.Load() != 1920 || effQ.Load() != 80 {
		t.Fatalf("stale gen=1 contaminated gen=2 state: q=%d w=%d", effQ.Load(), effW.Load())
	}
	if gapNew := p.hardPacingGap(t0.Add(2735*time.Millisecond), 2, 2000); gapNew != 0 {
		t.Fatalf("expected 0 pacing gap right after config reset, got %v", gapNew)
	}
}

func TestBitratePacerDynamicConvergence(t *testing.T) {
	// Simulate 60 seconds of continuous high-entropy dynamic frames across 300/500/1000/2000 kbps
	// and verify steady-state (10s..60s) and worst 5s rolling bitrate stay tightly bounded.
	for _, targetKbps := range []int{300, 500, 1000, 2000} {
		var p desktopBitratePacer
		var effQ, effW atomic.Int32
		cfg := DesktopStreamConfig{MaxWidth: 1280, Quality: 70, FPS: 24, MaxBitrateKbps: targetKbps}
		effQ.Store(int32(cfg.Quality))
		effW.Store(int32(cfg.MaxWidth))

		t0 := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
		now := t0
		p.reset(1, now)

		type frameRec struct {
			at    time.Time
			bytes int
		}
		var frames []frameRec
		rpcLatency := 70 * time.Millisecond

		for now.Sub(t0) < 60*time.Second {
			gap := p.hardPacingGap(now, 1, targetKbps)
			if gap > 0 {
				now = now.Add(gap)
				continue
			}
			forceKF := len(frames) == 0
			budget := streamFrameBudget(targetKbps, cfg.FPS, forceKF)
			resv := p.reserve(now, 1, targetKbps, forceKF, budget)

			// Realistic dynamic frame byte model proportional to width & quality
			w := int(effW.Load())
			q := int(effQ.Load())
			fBytes := int(float64(w*w) / (1280.0 * 1280.0) * (35000.0 + float64(q-35)*2500.0))
			if forceKF && fBytes > budget {
				fBytes = budget
			}
			if fBytes < 14000 {
				fBytes = 14000
			}
			now = now.Add(rpcLatency)
			p.release(1, resv)
			p.onFrame(now, 1, cfg, fBytes, w, false, false, &effQ, &effW)
			frames = append(frames, frameRec{at: now, bytes: fBytes})
		}

		// Steady-state bitrate (t=10s..60s)
		var steadyBytes int64
		for _, f := range frames {
			if f.at.Sub(t0) >= 10*time.Second && f.at.Sub(t0) <= 60*time.Second {
				steadyBytes += int64(f.bytes)
			}
		}
		steadyKbps := float64(steadyBytes) * 8.0 / 50.0 / 1000.0

		// Worst 5-second rolling window after 10s warm-up
		worst5sKbps := 0.0
		for sec := 10; sec <= 55; sec++ {
			ws := t0.Add(time.Duration(sec) * time.Second)
			we := ws.Add(5 * time.Second)
			var b int64
			for _, f := range frames {
				if !f.at.Before(ws) && f.at.Before(we) {
					b += int64(f.bytes)
				}
			}
			k := float64(b) * 8.0 / 5.0 / 1000.0
			if k > worst5sKbps {
				worst5sKbps = k
			}
		}

		t.Logf("target=%d kbps -> steady=%.1f kbps worst5s=%.1f kbps finalQ=%d finalW=%d frames=%d",
			targetKbps, steadyKbps, worst5sKbps, effQ.Load(), effW.Load(), len(frames))
		if steadyKbps > float64(targetKbps)*1.05 {
			t.Fatalf("target=%d kbps steady overshoot: %.1f kbps", targetKbps, steadyKbps)
		}
		if worst5sKbps > float64(targetKbps)*1.15 {
			t.Fatalf("target=%d kbps worst5s overshoot: %.1f kbps", targetKbps, worst5sKbps)
		}
	}
}

func TestFirstVideoConfig(t *testing.T) {
	for _, delay := range []time.Duration{0, 100 * time.Millisecond, 200 * time.Millisecond} {
		t.Run(delay.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				ready := make(chan struct{})
				start := time.Now()
				const grace = 150 * time.Millisecond
				var applied int
				go func() {
					time.Sleep(delay)
					applied = 500
					close(ready)
				}()
				if !waitForVideoConfig(t.Context(), ready, grace) || time.Since(start) != min(delay, grace) {
					t.Fatal("unexpected startup wait", time.Since(start))
				}
				if delay < grace && applied != 500 {
					t.Fatal("woke before applying bitrate")
				}
				<-ready
			})
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if waitForVideoConfig(ctx, make(chan struct{}), time.Hour) {
		t.Fatal("capture after cancellation")
	}
}

func TestMotionQualityPressure(t *testing.T) {
	for _, tt := range []struct {
		name     string
		fps      int
		inc      bool
		interval time.Duration
		want     int32
	}{
		{"scroll", 24, false, 375 * time.Millisecond, 35},
		{"tiles", 24, true, 375 * time.Millisecond, 60},
		{"requested slow", 2, false, 500 * time.Millisecond, 60},
		{"isolated", 24, false, time.Second, 60},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var p desktopBitratePacer
			var q, w atomic.Int32
			q.Store(60)
			w.Store(369)
			cfg := DesktopStreamConfig{MaxBitrateKbps: 500, MaxWidth: 1280, Quality: 60, FPS: tt.fps}
			now := time.Unix(0, 0)
			p.reset(1, now)
			for i := 0; i < 12; i++ {
				now = now.Add(tt.interval)
				p.onFrame(now, 1, cfg, 22019, 369, false, tt.inc, &q, &w)
				if i < 3 && q.Load() != 60 {
					t.Fatal("transient motion reduced quality")
				}
			}
			if q.Load() != tt.want || w.Load() != 369 {
				t.Fatalf("q=%d width=%d", q.Load(), w.Load())
			}
			p.onFrame(now.Add(time.Second), 1, cfg, 0, 369, true, false, &q, &w)
			if p.largeFullFrames != 0 {
				t.Fatal("stale motion after idle")
			}
			p.reset(2, now)
			if p.largeFullFrames != 0 {
				t.Fatal("stale motion after reset")
			}
		})
	}
}

func TestPreviewConfigIsTransient(t *testing.T) {
	cfg := DefaultDesktopStreamConfig()
	preview := captureConfig(cfg, false)
	if preview.MaxWidth != 640 || preview.Quality != 50 || preview.FPS != 8 || preview.MaxBitrateKbps != 500 {
		t.Fatalf("unsafe preview %+v", preview)
	}
	if got := captureConfig(cfg, true); got != cfg || got.MaxBitrateKbps != 0 {
		t.Fatal("explicit auto inherited preview")
	}
	cfg.MaxBitrateKbps = 1000
	if got := captureConfig(cfg, true); got != cfg {
		t.Fatal("lost explicit config")
	}
}

func TestIdleRefinement(t *testing.T) {
	for _, kbps := range []int{300, 500, 1000} {
		var p desktopBitratePacer
		var q, w atomic.Int32
		cfg := DesktopStreamConfig{MaxWidth: 1280, Quality: 70, FPS: 24, MaxBitrateKbps: kbps}
		q.Store(35)
		w.Store(473)
		now := time.Unix(100, 0)
		p.reset(1, now)
		step := func(n, width int, inc bool) {
			now = now.Add(200 * time.Millisecond)
			p.onFrame(now, 1, cfg, n, width, n == 0, inc, &q, &w)
		}
		take := func() bool { return p.takeIdleRefresh(now, 1, cfg, &q, &w) }
		// A single keyframe, a long idle and small HUD changes do not count as scrolling.
		step(100000, 473, false)
		for i := 0; i < 80; i++ {
			if i >= 30 && i < 40 {
				step(2000, 473, true)
			} else {
				step(0, 473, false)
			}
			if take() {
				t.Fatal("idle or HUD triggered refinement")
			}
		}
		for episode := 0; episode < 2; episode++ {
			// 5 seconds near the target, then freeze. No request before both
			// hysteresis and the byte window allow it.
			for i := 0; i < 25; i++ {
				step(kbps*24, 473, false)
			}
			if !p.idle.armed {
				t.Fatal("motion not detected")
			}
			for i := 0; i < 6; i++ {
				step(0, 473, false)
				if take() {
					t.Fatal("premature refresh")
				}
			}
			step(0, 473, false)
			if take() {
				t.Fatal("ignored rolling budget")
			}
			for i := 0; i < 20; i++ {
				step(0, 473, false)
			}
			if p.takeIdleRefresh(now, 2, cfg, &q, &w) {
				t.Fatal("stale generation")
			}
			reserved := p.reserve(now, 1, kbps, false, 24000)
			if take() {
				t.Fatal("refresh raced outstanding capture")
			}
			p.release(1, reserved)
			if !take() || take() || q.Load() != 70 || w.Load() != 1280 {
				t.Fatalf("refresh was not one-shot at %d kbps", kbps)
			}
			step(86000, 998, false)
			if w.Load() != 998 || q.Load() != 70 || p.hardPacingGap(now, 1, kbps) <= 0 {
				t.Fatalf("bad adoption or uncharged keyframe: w=%d q=%d", w.Load(), q.Load())
			}
			for i := 0; i < 70; i++ {
				step(0, 998, false)
				if take() {
					t.Fatal("repeated refresh while stationary")
				}
			}
		}
		for i := 0; i < 5; i++ {
			step(19000, 473, false)
		}
		p.reset(2, now)
		if p.idle != (idleRefinement{}) {
			t.Fatal("configuration preserved motion state")
		}
	}
}
