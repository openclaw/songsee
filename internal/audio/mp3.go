package audio

import (
	"errors"
	"io"

	"github.com/hajimehoshi/go-mp3"
)

// DecodeMP3If tries to decode MP3 data, returning ok=false when not MP3.
func DecodeMP3If(r io.ReadSeeker) (Audio, bool, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return Audio{}, false, err
	}
	// ADTS AAC and other MPEG audio layers share the sync prefix with Layer III.
	isMP3 := string(header[0:3]) == "ID3" || (header[0] == 0xFF && header[1]&0xE6 == 0xE2)
	_, _ = r.Seek(0, io.SeekStart)
	if !isMP3 {
		return Audio{}, false, nil
	}
	pcm, err := decodeMP3(r)
	return pcm, true, err
}

func decodeMP3(r io.Reader) (Audio, error) {
	dec, err := mp3.NewDecoder(r)
	if err != nil {
		return Audio{}, err
	}
	pcm, err := io.ReadAll(dec)
	if err != nil {
		return Audio{}, err
	}
	// go-mp3 always emits little-endian stereo int16, including for mono sources.
	if len(pcm)%4 != 0 {
		return Audio{}, errors.New("mp3: incomplete stereo frame")
	}
	return Audio{SampleRate: dec.SampleRate(), Samples: decodeWavPCM(pcm, 16, 2)}, nil
}
