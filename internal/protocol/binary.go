package protocol

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
)

// EncodeBinaryEnvelope packs an Envelope header and raw binary payload into one
// WebSocket binary frame: [4-byte big-endian headerLen][JSON header][binary].
func EncodeBinaryEnvelope(env Envelope) ([]byte, error) {
	hdrEnv := env
	hdrEnv.Binary = nil
	hdr, err := json.Marshal(hdrEnv)
	if err != nil {
		return nil, err
	}
	total := 4 + len(hdr) + len(env.Binary)
	if total > MaxFrameBytes {
		return nil, fmt.Errorf("binary frame too large: %d > %d", total, MaxFrameBytes)
	}
	frame := make([]byte, total)
	binary.BigEndian.PutUint32(frame[:4], uint32(len(hdr)))
	copy(frame[4:], hdr)
	copy(frame[4+len(hdr):], env.Binary)
	return frame, nil
}

// DecodeBinaryEnvelope unpacks a WebSocket binary frame produced by EncodeBinaryEnvelope.
func DecodeBinaryEnvelope(frame []byte, env *Envelope) error {
	if len(frame) < 4 {
		return errors.New("binary frame truncated: missing header length")
	}
	hdrLen := int(binary.BigEndian.Uint32(frame[:4]))
	if hdrLen <= 0 || 4+hdrLen > len(frame) {
		return fmt.Errorf("binary frame invalid header length: %d (frame %d)", hdrLen, len(frame))
	}
	if err := json.Unmarshal(frame[4:4+hdrLen], env); err != nil {
		return err
	}
	env.Binary = frame[4+hdrLen:]
	return nil
}
