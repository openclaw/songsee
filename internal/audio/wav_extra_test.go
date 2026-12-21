package audio

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestDecodeWAVWithExtraChunk(t *testing.T) {
	payload := []byte{0, 0, 0, 0}
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, uint32(4+(8+16)+(8+5)+(8+len(payload))))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	writeU32(buf, 16)
	writeU16(buf, 1)
	writeU16(buf, 1)
	writeU32(buf, 44100)
	writeU32(buf, 44100*2)
	writeU16(buf, 2)
	writeU16(buf, 16)

	buf.WriteString("JUNK")
	writeU32(buf, 5)
	buf.Write([]byte{1, 2, 3, 4, 5})
	buf.WriteByte(0)

	buf.WriteString("data")
	writeU32(buf, uint32(len(payload)))
	buf.Write(payload)

	pcm, err := DecodeBytes(buf.Bytes(), Options{})
	if err != nil {
		t.Fatalf("DecodeBytes: %v", err)
	}
	if len(pcm.Samples) == 0 {
		t.Fatalf("empty samples")
	}
}

func TestDecodeWAVMissingData(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, 4+(8+16))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	writeU32(buf, 16)
	writeU16(buf, 1)
	writeU16(buf, 1)
	writeU32(buf, 44100)
	writeU32(buf, 44100*2)
	writeU16(buf, 2)
	writeU16(buf, 16)

	if _, err := DecodeBytes(buf.Bytes(), Options{}); err == nil {
		t.Fatalf("expected error for missing data")
	}
}

func TestDecodeWAVHeaderOnly(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, 4)
	buf.WriteString("WAVE")
	if _, err := decodeWAV(bytes.NewReader(buf.Bytes())); err == nil {
		t.Fatalf("expected error")
	}
}

func TestDecodeWAVInvalidChannels(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, 4+(8+16)+(8+2))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	writeU32(buf, 16)
	writeU16(buf, 1)
	writeU16(buf, 0)
	writeU32(buf, 44100)
	writeU32(buf, 44100*2)
	writeU16(buf, 2)
	writeU16(buf, 16)

	buf.WriteString("data")
	writeU32(buf, 2)
	buf.Write([]byte{0, 0})

	if _, err := DecodeBytes(buf.Bytes(), Options{}); err == nil {
		t.Fatalf("expected error for channels")
	}
}

func TestDecodeWAVTruncatedData(t *testing.T) {
	for _, declared := range []uint32{9 << 20, 1 << 30, 0xffffffff} {
		data := makeWAVCustom(1, 16, []byte{0, 0, 0, 0}, 44100)
		binary.LittleEndian.PutUint32(data[40:44], declared)
		if _, err := decodeWAV(bytes.NewReader(data)); err == nil || !strings.Contains(err.Error(), "truncated") {
			t.Fatalf("declared %d bytes, want truncated data error, got %v", declared, err)
		}
	}
}

func TestDecodeWAVHugeFmtChunkSize(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, 4+8)
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	writeU32(buf, 0xffffffff)
	buf.Write([]byte{0, 0, 0, 0})

	_, err := decodeWAV(bytes.NewReader(buf.Bytes()))
	if err == nil {
		t.Fatal("expected error for huge fmt chunkSize")
	}
}

func TestDecodeWAVDataBeforeTruncatedFmt(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, 4+(8+4)+(8+40))
	buf.WriteString("WAVE")
	buf.WriteString("data")
	writeU32(buf, 4)
	buf.Write([]byte{0, 0, 0, 0})
	buf.WriteString("fmt ")
	writeU32(buf, (1<<20)+16)
	writeU16(buf, 1)
	writeU16(buf, 1)
	writeU32(buf, 44100)
	writeU32(buf, 44100*2)
	writeU16(buf, 2)
	writeU16(buf, 16)
	buf.Write(make([]byte, 24))

	_, err := DecodeBytes(buf.Bytes(), Options{})
	if err == nil || !strings.Contains(err.Error(), "truncated") {
		t.Fatalf("expected truncated fmt error, got %v", err)
	}
}

func TestDecodeWAVExtendedFmt(t *testing.T) {
	for _, size := range []int{2048, (1 << 20) + 16} {
		base := makeWAVCustom(1, 16, []byte{0, 0, 0, 0}, 44100)
		// Keep the format prefix and move the data chunk past the extension.
		data := make([]byte, len(base)+size-16)
		copy(data, base[:36])
		copy(data[20+size:], base[36:])
		binary.LittleEndian.PutUint32(data[4:8], uint32(len(data)-8))
		binary.LittleEndian.PutUint32(data[16:20], uint32(size))
		pcm, err := DecodeBytes(data, Options{})
		if err != nil || len(pcm.Samples) != 2 {
			t.Fatalf("fmt size %d: got %d samples, %v", size, len(pcm.Samples), err)
		}
	}
}

func TestDecodeWAVValidDataAboveOld32MiBCap(t *testing.T) {
	// 32 MiB + 4 bytes of 16-bit stereo is a valid native WAV that the
	// old fixed ceilings rejected before --duration could slice it.
	payload := make([]byte, (32<<20)+4)
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, uint32(4+(8+16)+(8+len(payload))))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	writeU32(buf, 16)
	writeU16(buf, 1)
	writeU16(buf, 2)
	writeU32(buf, 44100)
	writeU32(buf, 44100*4)
	writeU16(buf, 4)
	writeU16(buf, 16)
	buf.WriteString("data")
	writeU32(buf, uint32(len(payload)))
	buf.Write(payload)

	pcm, err := decodeWAV(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("valid native WAV above 32 MiB: %v", err)
	}
	if len(pcm.Samples) != len(payload)/4 {
		t.Fatalf("samples=%d want %d", len(pcm.Samples), len(payload)/4)
	}
}

func TestDecodeWAVLargeUnknownChunkNotCapped(t *testing.T) {
	payload := []byte{0, 0, 0, 0}
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, uint32(4+(8+16)+(8+4)+(8+len(payload))))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	writeU32(buf, 16)
	writeU16(buf, 1)
	writeU16(buf, 1)
	writeU32(buf, 44100)
	writeU32(buf, 44100*2)
	writeU16(buf, 2)
	writeU16(buf, 16)
	buf.WriteString("JUNK")
	writeU32(buf, 40<<20)
	buf.Write([]byte{1, 2, 3, 4})
	buf.WriteString("data")
	writeU32(buf, uint32(len(payload)))
	buf.Write(payload)

	_, err := decodeWAV(bytes.NewReader(buf.Bytes()))
	if err != nil && strings.Contains(err.Error(), "too large") {
		t.Fatalf("seek-only unknown chunk was size-capped: %v", err)
	}
}

func TestDecodeWAVFloatUnsupportedBits(t *testing.T) {
	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, 4+(8+16)+(8+3))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	writeU32(buf, 16)
	writeU16(buf, 3)
	writeU16(buf, 1)
	writeU32(buf, 44100)
	writeU32(buf, 44100*3)
	writeU16(buf, 3)
	writeU16(buf, 24)

	buf.WriteString("data")
	writeU32(buf, 3)
	buf.Write([]byte{0, 0, 0})

	if _, err := DecodeBytes(buf.Bytes(), Options{}); err == nil {
		t.Fatalf("expected error for float bit depth")
	}
}
