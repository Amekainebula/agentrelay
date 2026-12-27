package controller

import (
	"context"
	"time"

	"agentrelay/internal/protocol"
)

func emitSample(out chan<- any, sample any) {
	select {
	case out <- sample:
	default: // Drop diagnostics rather than delaying the interactive path.
	}
}

// Do not include input payloads, coordinates or error text.
func inputSample(item DesktopInputItem, kind string, written, finished time.Time, err error) map[string]any {
	s := map[string]any{"type": "input_ack", "config_id": item.configID, "kind": kind, "event_id": item.eventID, "coalesced": item.coalesced, "ok": err == nil}
	if !written.IsZero() {
		s["queue_ms"] = float64(written.Sub(item.enqueued).Microseconds()) / 1000
		if err == nil {
			s["ack_ms"] = float64(finished.Sub(written).Microseconds()) / 1000
		}
	}
	return s
}

func runDesktopProbes(ctx context.Context, c *Client, enabled func() bool, out chan<- any) {
	for id := uint64(1); ; id++ {
		// Wait after completion too. A slow probe cannot create catch-up bursts.
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if !enabled() {
			continue
		}
		probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		var pong protocol.DesktopPing
		start := time.Now()
		err := c.Call(probeCtx, protocol.ActionDesktopPing, protocol.DesktopPing{Probe: id}, &pong)
		elapsed := time.Since(start)
		cancel()
		sample := map[string]any{"type": "desktop_probe"}
		if err == nil && pong.Probe == id {
			sample["session_rtt_ms"] = float64(elapsed.Microseconds()) / 1000
		}
		emitSample(out, sample)
	}
}

// FrameDelivery contains controller-local measurements and capture watermarks.
type FrameDelivery struct {
	ConfigID, Generation, Pointer, Click uint64
	Separate                             bool
	Elapsed                              time.Duration
	Kbps                                 int64
	FPS                                  float64
}

// Metadata defines the controller-to-WebView JSON message for both frontends.
func (m FrameDelivery) Metadata(r protocol.ScreenCaptureResp, payloadBytes int) map[string]any {
	return map[string]any{
		"type":              "frame_meta",
		"config_id":         m.ConfigID,
		"cfg_gen":           m.Generation,
		"frame_id":          r.FrameID,
		"base_frame_id":     r.BaseFrameID,
		"separate_cursor":   m.Separate,
		"cursor_in_image":   r.CursorInImage,
		"cursor_image_x":    r.CursorImageX,
		"cursor_image_y":    r.CursorImageY,
		"confirmed_pointer": m.Pointer,
		"confirmed_click":   m.Click,
		"capture_rpc_ms":    float64(m.Elapsed.Microseconds()) / 1000,
		"target_timing":     r.Timing,
		"display_id":        r.DisplayID,
		"capture_rect":      r.CaptureRect,
		"image_width":       r.ImageWidth,
		"image_height":      r.ImageHeight,
		"dpi_scale":         r.DPIScale,
		"bytes":             payloadBytes,
		"bitrate_kbps":      m.Kbps,
		"rtt_ms":            m.Elapsed.Milliseconds(),
		"fps":               m.FPS,
		"unchanged":         r.Unchanged,
		"incremental":       r.Incremental,
		"tiles":             r.Tiles,
	}
}
