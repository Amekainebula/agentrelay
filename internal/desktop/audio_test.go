package desktop

import (
	"encoding/binary"
	"math"
	"runtime"
	"testing"
	"time"
)

func TestConvertAndResampleToPCM16(t *testing.T) {
	// Generate 480 frames of 48kHz stereo float32 sine wave -> expect ~240 frames at 24kHz stereo PCM16.
	srcRate := 48000
	frames := 480
	raw := make([]byte, frames*2*4)
	for i := 0; i < frames; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/float64(srcRate)))
		binary.LittleEndian.PutUint32(raw[i*8:i*8+4], math.Float32bits(v))
		binary.LittleEndian.PutUint32(raw[i*8+4:i*8+8], math.Float32bits(-v))
	}
	out, silent := convertAndResampleToPCM16(raw, frames, srcRate, 2, true)
	if silent {
		t.Fatal("expected non-silent output for 440Hz sine wave")
	}
	wantBytes := (frames / 2) * AudioBytesPerFrame
	if len(out) != wantBytes {
		t.Fatalf("len(out) = %d, want %d", len(out), wantBytes)
	}

	// Silence detection on all-zero float32 input.
	zero := make([]byte, frames*2*4)
	_, silentZero := convertAndResampleToPCM16(zero, frames, srcRate, 2, true)
	if !silentZero {
		t.Fatal("expected zero buffer to be detected as silent")
	}
}

func TestWindowsAudioLoopbackLifecycle(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows-only live WASAPI smoke test")
	}
	defer StopAudioCapture()

	chunk, err := PullAudioChunk(false, 16384, 80*time.Millisecond)
	if err != nil {
		t.Skipf("no active audio endpoint in test environment: %v", err)
	}
	if chunk.SampleRate != AudioSampleRate || chunk.Channels != AudioChannels {
		t.Fatalf("unexpected format: %+v", chunk)
	}
	t.Logf("WASAPI loopback active: mode=%s sampleRate=%d ch=%d silent=%v bytes=%d", chunk.Mode, chunk.SampleRate, chunk.Channels, chunk.Silent, len(chunk.Data))
	StopAudioCapture()
}
