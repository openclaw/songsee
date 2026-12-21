// Package audio handles decoding audio into mono float samples.
package audio

import (
	"bytes"
	"fmt"
	"io"
	"os"
)

// DecodeFile reads an audio file, decoding WAV/MP3 and falling back to ffmpeg.
func DecodeFile(path string, opts Options) (Audio, error) {
	file, err := os.Open(path)
	if err != nil {
		return Audio{}, err
	}
	defer func() { _ = file.Close() }()

	return decode(file, path, opts)
}

// DecodeBytes decodes audio data from a byte slice.
func DecodeBytes(data []byte, opts Options) (Audio, error) {
	return decode(bytes.NewReader(data), "", opts)
}

func decode(r io.ReadSeeker, path string, opts Options) (Audio, error) {
	if pcm, ok, err := DecodeWAVIf(r); ok {
		return pcm, err
	}
	if pcm, ok, err := DecodeMP3If(r); ok {
		return pcm, err
	}

	var stdin io.Reader
	if path == "" {
		if _, err := r.Seek(0, io.SeekStart); err != nil {
			return Audio{}, err
		}
		stdin = r
	}
	pcm, err := DecodeWithFFmpeg(path, stdin, opts.SampleRate, opts.FFmpegPath, opts.FFmpegTimeout)
	if err != nil {
		return Audio{}, fmt.Errorf("%w; ffmpeg fallback failed: %v", ErrUnsupported, err)
	}
	return pcm, nil
}

// DecodeReader decodes audio data from an io.Reader.
func DecodeReader(r io.Reader, opts Options) (Audio, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Audio{}, err
	}
	return DecodeBytes(data, opts)
}
