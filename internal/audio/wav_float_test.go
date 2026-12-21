package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"
)

func TestDecodeWAVFloat(t *testing.T) {
	for _, bits := range []int{32, 64} {
		var data bytes.Buffer
		want := []float64{0.5, -0.25}
		for _, v := range want {
			if bits == 32 {
				writeU32(&data, math.Float32bits(float32(v)))
			} else {
				_ = binary.Write(&data, binary.LittleEndian, v)
			}
		}
		pcm, err := DecodeBytes(makeWAVCustom(3, bits, data.Bytes(), 44100), Options{})
		if err != nil || !slices.Equal(pcm.Samples, want) {
			t.Fatalf("float%d: got %v, %v, want %v", bits, pcm.Samples, err, want)
		}
	}
}

func writeU16(buf *bytes.Buffer, v uint16) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
}

func writeU32(buf *bytes.Buffer, v uint32) {
	buf.WriteByte(byte(v))
	buf.WriteByte(byte(v >> 8))
	buf.WriteByte(byte(v >> 16))
	buf.WriteByte(byte(v >> 24))
}
