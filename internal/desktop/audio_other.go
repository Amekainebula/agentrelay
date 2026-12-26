//go:build !windows

package desktop

import (
	"errors"
	"time"
)

func pullAudioChunkImpl(_ bool, _ int, _ time.Duration) (AudioChunk, error) {
	return AudioChunk{}, errors.New("当前系统暂不支持电脑声音采集（目前仅支持 Windows 被控端）")
}

func stopAudioCaptureImpl() {}
