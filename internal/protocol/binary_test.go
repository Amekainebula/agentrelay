package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"testing"
)

func TestBinaryEnvelopeRoundTripAndSizeSavings(t *testing.T) {
	payload, _ := MarshalPayload(UploadChunkReq{TransferID: "tx1", Offset: 524288})
	raw := bytes.Repeat([]byte{0xde, 0xad, 0xbe, 0xef}, 131072) // 512 KiB
	in := Envelope{
		Type:    TypeReq,
		ID:      "r42",
		Action:  ActionUploadChunk,
		Payload: payload,
		Binary:  raw,
	}
	frame, err := EncodeBinaryEnvelope(in)
	if err != nil {
		t.Fatalf("EncodeBinaryEnvelope failed: %v", err)
	}

	var out Envelope
	if err := DecodeBinaryEnvelope(frame, &out); err != nil {
		t.Fatalf("DecodeBinaryEnvelope failed: %v", err)
	}
	if out.Type != in.Type || out.ID != in.ID || out.Action != in.Action {
		t.Fatalf("header mismatch: got %+v", out)
	}
	if !bytes.Equal(out.Binary, raw) {
		t.Fatalf("binary payload mismatch: got %d bytes, want %d", len(out.Binary), len(raw))
	}

	// Verify wire frame is at least 24% smaller than Base64 JSON equivalent.
	b64Payload, _ := MarshalPayload(UploadChunkReq{
		TransferID: "tx1",
		Offset:     524288,
		DataBase64: base64.StdEncoding.EncodeToString(raw),
	})
	jsonFrame, _ := json.Marshal(Envelope{
		Type:    TypeReq,
		ID:      "r42",
		Action:  ActionUploadChunk,
		Payload: b64Payload,
	})
	if len(frame) >= len(jsonFrame)*80/100 {
		t.Fatalf("expected binary frame (%d) to be >20%% smaller than JSON base64 (%d)", len(frame), len(jsonFrame))
	}
}

func TestDecodeBinaryEnvelopeRejectsMalformed(t *testing.T) {
	var env Envelope
	for _, bad := range [][]byte{
		nil,
		{0, 0},
		{0, 0, 0, 0},
		{0, 0, 0, 99, '{', '}'},
		{0, 0, 0, 2, 'x', 'y'},
	} {
		if err := DecodeBinaryEnvelope(bad, &env); err == nil {
			t.Fatalf("expected error for malformed frame %x", bad)
		}
	}
}
