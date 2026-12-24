package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"strings"
	"testing"
)

func TestDecodeWAVExtensiblePCM(t *testing.T) {
	data := makeExtensibleWAV(1, 16, []byte{0x00, 0x40, 0x00, 0xc0})
	pcm, err := DecodeBytes(data, Options{})
	if err != nil || !slices.Equal(pcm.Samples, []float64{0.5, -0.5}) {
		t.Fatalf("extensible PCM: got %v, %v, want [0.5 -0.5]", pcm.Samples, err)
	}
}

func TestDecodeWAVExtensibleShortGUID(t *testing.T) {
	data := makeExtensibleWAV(1, 16, []byte{0x00, 0x40})
	binary.LittleEndian.PutUint32(data[16:20], 39)
	_, err := DecodeBytes(data, Options{})
	if err == nil || !strings.Contains(err.Error(), "unsupported format") {
		t.Fatalf("39-byte extensible fmt: got %v, want unsupported format", err)
	}
}

func TestDecodeWAVExtensibleFloat(t *testing.T) {
	var payload bytes.Buffer
	writeU32(&payload, math.Float32bits(-0.25))
	data := makeExtensibleWAV(3, 32, payload.Bytes())
	pcm, err := DecodeBytes(data, Options{})
	if err != nil || !slices.Equal(pcm.Samples, []float64{-0.25}) {
		t.Fatalf("extensible float: got %v, %v, want [-0.25]", pcm.Samples, err)
	}
}

func makeExtensibleWAV(subtype uint32, bits uint16, payload []byte) []byte {
	buf := &bytes.Buffer{}
	riffSize := 4 + (8 + 40) + (8 + len(payload))

	buf.WriteString("RIFF")
	writeU32(buf, uint32(riffSize))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	writeU32(buf, 40)
	writeU16(buf, 0xFFFE)
	writeU16(buf, 1)
	writeU32(buf, 44100)
	writeU32(buf, 44100*uint32(bits/8))
	writeU16(buf, bits/8)
	writeU16(buf, bits)
	writeU16(buf, 22)
	writeU16(buf, bits)
	writeU32(buf, 1)
	writeU32(buf, subtype)
	buf.Write([]byte{
		0x00, 0x00,
		0x10, 0x00,
		0x80, 0x00,
		0x00, 0xAA, 0x00, 0x38, 0x9B, 0x71,
	})

	buf.WriteString("data")
	writeU32(buf, uint32(len(payload)))
	buf.Write(payload)
	return buf.Bytes()
}
