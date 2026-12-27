package controller

import (
	"sync"
	"sync/atomic"
	"time"
)

type bitrateSample struct {
	at    time.Time
	bytes int
}

const (
	bitrateHeadroom = 0.94
	maxDebtSeconds  = 0.95
	minDebtSeconds  = -0.20
	maxPacingGap    = 950 * time.Millisecond
)

// One refinement per sustained motion episode. Static startup, isolated
// repaints and HUD tiles never arm it. All access is under the pacer lock.
type idleRefinement struct {
	lastChange           time.Time
	fullRun, idleSamples int
	armed, refreshing    bool
}

func (r *idleRefinement) observe(now time.Time, unchanged, incremental bool) {
	if unchanged {
		r.fullRun = 0
		r.idleSamples++
		return
	}
	r.idleSamples = 0
	if incremental || now.Sub(r.lastChange) > time.Second {
		r.fullRun = 0
	}
	r.lastChange = now
	if !incremental {
		r.fullRun++
		if r.fullRun >= 3 {
			r.armed = true
		}
	}
}

// At most half a five-second payload window, with a bounded one-off burst.
// Keep the faster cold-start budget separate from an idle detail pass.
func idleFrameBudget(kbps int) int {
	return min(320<<10, int(float64(kbps)*125*bitrateHeadroom*2.5))
}

// Spend only available rolling-window headroom. The scheduler serializes
// this keyframe so its actual encoded width becomes the very next baseline.
func (p *desktopBitratePacer) takeIdleRefresh(now time.Time, gen uint64, cfg DesktopStreamConfig, effQ, effW *atomic.Int32) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if gen != p.gen || cfg.MaxBitrateKbps <= 0 || !p.idle.armed || p.idle.idleSamples < 3 ||
		now.Sub(p.idle.lastChange) < 1250*time.Millisecond || p.inFlightReserved > 0 || p.debtBytes > 0 {
		return false
	}
	if int(effW.Load()) >= cfg.MaxWidth && int(effQ.Load()) >= cfg.Quality {
		return false
	}
	budget := idleFrameBudget(cfg.MaxBitrateKbps)
	if float64(p.bytes5s+int64(budget)) > 5*float64(cfg.MaxBitrateKbps)*125*bitrateHeadroom {
		return false
	}
	p.idle = idleRefinement{refreshing: true}
	p.widthCause = "native"
	effW.Store(int32(cfg.MaxWidth))
	effQ.Store(int32(cfg.Quality))
	return true
}

type desktopBitratePacer struct {
	mu               sync.Mutex
	gen              uint64
	debtBytes        float64
	lastAt           time.Time
	inFlightReserved float64
	emaFrameBytes    float64
	genFrames        int
	firstFrameAt     time.Time
	firstFrameBytes  int64
	samples5s        []bitrateSample
	bytes5s          int64
	lastQAt          time.Time
	lastWAt          time.Time
	widthCause       string
	largeFullFrames  int
	idle             idleRefinement
}

func (p *desktopBitratePacer) reset(gen uint64, now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.gen = gen
	p.debtBytes = 0
	p.lastAt = now
	p.inFlightReserved = 0
	p.emaFrameBytes = 0
	p.genFrames = 0
	p.idle = idleRefinement{}
	p.largeFullFrames = 0
	p.firstFrameAt = time.Time{}
	p.firstFrameBytes = 0
	p.samples5s = nil
	p.bytes5s = 0
	p.lastQAt = time.Time{}
	p.lastWAt = time.Time{}
	p.widthCause = "native"
}

func (p *desktopBitratePacer) currentWidthCause() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.widthCause == "" {
		return "native"
	}
	return p.widthCause
}

func (p *desktopBitratePacer) drainLocked(now time.Time, targetKbps int) float64 {
	if targetKbps <= 0 {
		p.lastAt = now
		return 0
	}
	budgetBps := float64(targetKbps) * 1000.0 / 8.0 * bitrateHeadroom
	if !p.lastAt.IsZero() && now.After(p.lastAt) {
		dt := now.Sub(p.lastAt).Seconds()
		p.debtBytes -= budgetBps * dt
		minDebt := budgetBps * minDebtSeconds
		if p.debtBytes < minDebt {
			p.debtBytes = minDebt
		}
	}
	p.lastAt = now
	return budgetBps
}

func streamFrameBudget(targetKbps, fps int, forceKF bool) int {
	if targetKbps <= 0 {
		return 0
	}
	budgetBps := targetKbps * 1000 / 8
	perFrame := budgetBps / max(1, fps)
	if forceKF {
		// 300 kbps -> 96 KiB, 500 kbps -> ~104 KiB (trims weak-net cold start & post-KF stall),
		// At 1000 kbps the floor is ~208 KiB. Larger budgets cap the floor at 320 KiB.
		kfFloor := min(320<<10, max(96<<10, budgetBps*17/10))
		perFrame = max(perFrame*4, kfFloor)
	} else {
		nonKFFloor := min(64<<10, max(24<<10, budgetBps/3))
		perFrame = max(perFrame*2, nonKFFloor)
	}
	if perFrame > 1400<<10 {
		perFrame = 1400 << 10
	}
	return perFrame
}

func (p *desktopBitratePacer) hardPacingGap(now time.Time, gen uint64, targetKbps int) time.Duration {
	if targetKbps <= 0 {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if gen != p.gen {
		return 0
	}
	budgetBps := p.drainLocked(now, targetKbps)
	effective := p.debtBytes + p.inFlightReserved
	if effective <= 0 || budgetBps <= 0 {
		return 0
	}
	gap := time.Duration((effective / budgetBps) * float64(time.Second))
	if gap > maxPacingGap {
		gap = maxPacingGap
	}
	return gap
}

func (p *desktopBitratePacer) reserve(now time.Time, gen uint64, targetKbps int, forceKF bool, maxFrameBytes int) float64 {
	if targetKbps <= 0 {
		return 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if gen != p.gen {
		return 0
	}
	budgetBps := p.drainLocked(now, targetKbps)
	est := p.emaFrameBytes
	if forceKF {
		est = min(float64(maxFrameBytes), budgetBps*0.80)
	} else if est <= 0 {
		est = min(float64(maxFrameBytes), budgetBps*0.25)
	}
	if est < 0 {
		est = 0
	}
	p.inFlightReserved += est
	return est
}

func (p *desktopBitratePacer) release(gen uint64, reserved float64) {
	if reserved <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if gen != p.gen {
		return
	}
	p.inFlightReserved -= reserved
	// Floating-point subtraction can leave a fraction of a byte after
	// overlapping reservations drain. No real reservation is this small.
	if p.inFlightReserved < 0.5 {
		p.inFlightReserved = 0
	}
}

func (p *desktopBitratePacer) onFrame(now time.Time, gen uint64, curCfg DesktopStreamConfig, frameBytes, imgWidth int, unchanged, incremental bool, effQ, effW *atomic.Int32) {
	if curCfg.MaxBitrateKbps <= 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if gen != p.gen {
		return
	}
	budgetBps := p.drainLocked(now, curCfg.MaxBitrateKbps)
	cutoff5s := now.Add(-5 * time.Second)
	keep := 0
	for keep < len(p.samples5s) && p.samples5s[keep].at.Before(cutoff5s) {
		p.bytes5s -= int64(p.samples5s[keep].bytes)
		keep++
	}
	if keep > 0 {
		p.samples5s = p.samples5s[keep:]
	}
	if p.bytes5s < 0 {
		p.bytes5s = 0
	}
	p.idle.observe(now, unchanged, incremental)
	if unchanged {
		p.largeFullFrames = 0
		p.emaFrameBytes *= 0.5
		if p.emaFrameBytes < 512 {
			p.emaFrameBytes = 0
		}
		return
	}

	p.genFrames++
	if p.genFrames == 1 {
		p.firstFrameAt = now
		p.firstFrameBytes = int64(frameBytes)
	}
	// Always account 100% of real transmitted bytes (keyframes + full + incremental) in debt and 5s window.
	p.debtBytes += float64(frameBytes)
	maxDebt := budgetBps * maxDebtSeconds
	if p.debtBytes > maxDebt {
		p.debtBytes = maxDebt
	}
	if p.emaFrameBytes <= 0 {
		p.emaFrameBytes = float64(frameBytes)
	} else {
		p.emaFrameBytes = 0.35*float64(frameBytes) + 0.65*p.emaFrameBytes
	}
	p.samples5s = append(p.samples5s, bitrateSample{at: now, bytes: frameBytes})
	p.bytes5s += int64(frameBytes)

	span := 1.0
	if len(p.samples5s) > 1 {
		if d := now.Sub(p.samples5s[0].at).Seconds(); d > span {
			span = d
		}
		if span > 5.0 {
			span = 5.0
		}
	}
	kbps5s := int64(float64(p.bytes5s) * 8.0 / span / 1000.0)

	// Separate steady-state adaptation rate from the single cold-start keyframe burst during the first 5s
	// so static or small-HUD scenes do not falsely shrink quality/width solely due to Frame 1's keyframe bytes.
	// Real transmitted incremental/full frames after Frame 1 are NEVER exempted from pacing or adaptation.
	adaptKbps5s := kbps5s
	if p.genFrames >= 2 && p.firstFrameBytes > 0 && !p.firstFrameAt.IsZero() && now.Sub(p.firstFrameAt) < 5*time.Second {
		postBytes := p.bytes5s - p.firstFrameBytes
		if postBytes < 0 {
			postBytes = 0
		}
		postSpan := now.Sub(p.firstFrameAt).Seconds()
		if postSpan < 1.0 {
			postSpan = 1.0
		}
		adaptKbps5s = int64(float64(postBytes) * 8.0 / postSpan / 1000.0)
	}

	cutoff1s := now.Add(-1 * time.Second)
	var bytes1s int64
	for i := len(p.samples5s) - 1; i >= 0; i-- {
		if p.samples5s[i].at.Before(cutoff1s) {
			break
		}
		if i == 0 && p.genFrames >= 2 && p.samples5s[i].at.Equal(p.firstFrameAt) {
			continue
		}
		bytes1s += int64(p.samples5s[i].bytes)
	}
	kbps1s := bytes1s * 8 / 1000

	// Adopt host downscale immediately so the next frame matches tileBase (zero keyframe storm).
	ew := int(effW.Load())
	if imgWidth >= 320 && imgWidth < ew {
		effW.Store(int32(imgWidth))
		p.lastWAt = now
		p.widthCause = "encoder"
		ew = imgWidth
	}

	// The refresh has already been charged to debt and the rolling window.
	// Treat it like a keyframe, not a new burst of motion.
	if p.idle.refreshing {
		p.idle = idleRefinement{}
		p.largeFullFrames = 0
		p.lastQAt, p.lastWAt = now, now
		return
	}

	minAdaptW := 480
	if curCfg.MaxBitrateKbps < 450 {
		minAdaptW = 384
	}
	if curCfg.MaxWidth < minAdaptW {
		minAdaptW = curCfg.MaxWidth
	}
	target := int64(curCfg.MaxBitrateKbps)
	q := int(effQ.Load())
	overPressure := p.genFrames >= 3 && (adaptKbps5s > target*104/100 || (p.debtBytes > budgetBps*0.60 && kbps1s > target*95/100))
	underPressure := p.genFrames >= 3 && adaptKbps5s < target*60/100 && kbps1s < target*65/100 && p.debtBytes < budgetBps*0.15

	// Pacing alone can make a slow stream look healthy: large full JPEGs
	// consume the entire byte budget at only 2-3 FPS. After three consecutive
	// expensive full updates, trade quality for cadence, never width. Exclude
	// the initial keyframe, tile updates and occasional isolated repaints.
	const motionFPS = 4
	if !incremental && curCfg.FPS >= motionFPS && p.genFrames > 1 &&
		float64(frameBytes)*motionFPS > budgetBps && len(p.samples5s) > 1 &&
		now.Sub(p.samples5s[len(p.samples5s)-2].at) <= 750*time.Millisecond {
		p.largeFullFrames++
	} else {
		p.largeFullFrames = 0
	}
	if overPressure || p.largeFullFrames >= 3 {
		if q > 35 && (p.lastQAt.IsZero() || now.Sub(p.lastQAt) >= 600*time.Millisecond) {
			q = max(35, q-10)
			effQ.Store(int32(q))
			p.lastQAt = now
		} else if overPressure && q <= 35 && ew > minAdaptW && (p.lastWAt.IsZero() || now.Sub(p.lastWAt) >= 1500*time.Millisecond) {
			nextW := max(minAdaptW, ew*80/100)
			if nextW < ew {
				effW.Store(int32(nextW))
				p.lastWAt = now
				p.widthCause = "controller"
			}
		}
	} else if underPressure {
		if q < curCfg.Quality && (p.lastQAt.IsZero() || now.Sub(p.lastQAt) >= 1500*time.Millisecond) {
			q = min(curCfg.Quality, q+5)
			effQ.Store(int32(q))
			p.lastQAt = now
		} else if q >= curCfg.Quality && ew < curCfg.MaxWidth && (p.lastWAt.IsZero() || now.Sub(p.lastWAt) >= 5*time.Second) {
			nextW := min(curCfg.MaxWidth, ew*120/100)
			if nextW > ew {
				effW.Store(int32(nextW))
				p.lastWAt = now
				if nextW >= curCfg.MaxWidth {
					p.widthCause = "native"
				} else {
					p.widthCause = "controller"
				}
			}
		}
	}
}
