package desktop

import (
	"encoding/binary"
	"math"
	"time"
)

const (
	// AudioSampleRate is the normalized output sample rate (24 kHz covers 12 kHz bandwidth at ~768 kbps stereo PCM16).
	AudioSampleRate = 24000
	// AudioChannels is the normalized output channel count (stereo).
	AudioChannels = 2
	// AudioBytesPerFrame is 2 channels * 2 bytes (int16 LE).
	AudioBytesPerFrame = AudioChannels * 2
)

// AudioChunk holds one captured PCM16 stereo audio segment.
type AudioChunk struct {
	Data       []byte
	SampleRate int
	Channels   int
	Seq        uint64
	Silent     bool
	HostMuted  bool
	Mode       string // "process" | "device"
}

// convertAndResampleToPCM16 converts interleaved float32 or int16 PCM at (srcRate, srcCh)
// into interleaved little-endian int16 stereo PCM at AudioSampleRate.
// Returns (nil, true) when the entire chunk is silent.
func convertAndResampleToPCM16(raw []byte, frames, srcRate, srcCh int, isFloat bool) ([]byte, bool) {
	if frames <= 0 || srcRate <= 0 || srcCh <= 0 {
		return nil, true
	}
	bytesPerSample := 2
	if isFloat {
		bytesPerSample = 4
	}
	need := frames * srcCh * bytesPerSample
	if len(raw) < need {
		frames = len(raw) / (srcCh * bytesPerSample)
		if frames <= 0 {
			return nil, true
		}
	}

	readStereo := func(frameIdx int) (float32, float32) {
		base := frameIdx * srcCh * bytesPerSample
		var l, r float32
		if isFloat {
			l = math.Float32frombits(binary.LittleEndian.Uint32(raw[base : base+4]))
			if srcCh >= 2 {
				r = math.Float32frombits(binary.LittleEndian.Uint32(raw[base+4 : base+8]))
			} else {
				r = l
			}
		} else {
			l = float32(int16(binary.LittleEndian.Uint16(raw[base:base+2]))) / 32768.0
			if srcCh >= 2 {
				r = float32(int16(binary.LittleEndian.Uint16(raw[base+2:base+4]))) / 32768.0
			} else {
				r = l
			}
		}
		return l, r
	}

	outFrames := frames
	if srcRate != AudioSampleRate {
		outFrames = int(math.Round(float64(frames) * float64(AudioSampleRate) / float64(srcRate)))
		if outFrames < 1 {
			outFrames = 1
		}
	}

	out := make([]byte, outFrames*AudioBytesPerFrame)
	ratio := float64(srcRate) / float64(AudioSampleRate)
	var peak int32
	for i := 0; i < outFrames; i++ {
		var fl, fr float32
		if srcRate == AudioSampleRate {
			fl, fr = readStereo(i)
		} else {
			pos := float64(i) * ratio
			i0 := int(pos)
			if i0 >= frames {
				i0 = frames - 1
			}
			i1 := i0 + 1
			if i1 >= frames {
				i1 = frames - 1
			}
			frac := float32(pos - float64(i0))
			l0, r0 := readStereo(i0)
			l1, r1 := readStereo(i1)
			fl = l0 + (l1-l0)*frac
			fr = r0 + (r1-r0)*frac
		}
		il := floatToInt16(fl)
		ir := floatToInt16(fr)
		if v := absInt32(int32(il)); v > peak {
			peak = v
		}
		if v := absInt32(int32(ir)); v > peak {
			peak = v
		}
		off := i * 4
		binary.LittleEndian.PutUint16(out[off:off+2], uint16(il))
		binary.LittleEndian.PutUint16(out[off+2:off+4], uint16(ir))
	}
	// Treat sub-LSB noise floor (<= 2) as silent to avoid wasting bandwidth on idle audio streams.
	if peak <= 2 {
		return nil, true
	}
	return out, false
}

func floatToInt16(v float32) int16 {
	if v > 1.0 {
		v = 1.0
	} else if v < -1.0 {
		v = -1.0
	}
	return int16(v * 32767.0)
}

func absInt32(v int32) int32 {
	if v < 0 {
		return -v
	}
	return v
}

// isPCM16Silent reports whether all int16 samples in pcm are effectively silent.
func isPCM16Silent(pcm []byte) bool {
	for i := 0; i+1 < len(pcm); i += 2 {
		v := int16(binary.LittleEndian.Uint16(pcm[i : i+2]))
		if v > 2 || v < -2 {
			return false
		}
	}
	return true
}

// PullAudioChunk ensures audio capture is active with the requested host mute preference
// and returns the next buffered PCM16 stereo audio chunk (waiting up to waitDur).
func PullAudioChunk(muteHost bool, maxBytes int, waitDur time.Duration) (AudioChunk, error) {
	return pullAudioChunkImpl(muteHost, maxBytes, waitDur)
}

// StopAudioCapture stops any active system audio capture and restores host mute state.
func StopAudioCapture() {
	stopAudioCaptureImpl()
}
