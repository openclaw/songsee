package main

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
	"time"
)

func TestRunMP3E2E(t *testing.T) {
	input := testdataPath(t, "sine.mp3")
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "spectro.jpg")

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{
		"--width", "320",
		"--height", "180",
		"--start", "0.2",
		"--duration", "0.5",
		"--style", "magma",
		"--output", outPath,
		input,
	}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if stdout.String() == "" {
		t.Fatalf("expected stdout output")
	}
	info, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("missing output: %v", err)
	}
	if info.Size() == 0 {
		t.Fatalf("empty output")
	}

	file, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer func() { _ = file.Close() }()
	img, _, err := image.Decode(file)
	if err != nil {
		t.Fatalf("decode image: %v", err)
	}
	if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 180 {
		t.Fatalf("size mismatch")
	}
	if flatImage(img) {
		t.Fatalf("image appears flat")
	}
}

func TestRunFromStdinPNG(t *testing.T) {
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "spectro.png")

	wav := makeWAV([]int16{0, 2000, -2000, 0, 1000, -1000}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{
		"--format", "png",
		"--output", outPath,
		"-",
	}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	file, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer func() { _ = file.Close() }()
	if _, err := png.Decode(file); err != nil {
		t.Fatalf("decode png: %v", err)
	}
}

func TestRunVersion(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--version"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if stdout.String() == "" {
		t.Fatalf("expected version output")
	}
}

func TestRunLoudnessFloatWAV(t *testing.T) {
	for _, tc := range []struct {
		name   string
		sample float32
		valid  bool
	}{
		{"finite", 0.5, true},
		{"nan", float32(math.NaN()), false},
		{"positive infinity", float32(math.Inf(1)), false},
		{"negative infinity", float32(math.Inf(-1)), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const frames = 4096
			wav := &bytes.Buffer{}
			wav.WriteString("RIFF")
			writeU32(wav, 36+frames*4)
			wav.WriteString("WAVEfmt ")
			writeU32(wav, 16)
			writeU16(wav, 3) // IEEE float
			writeU16(wav, 1)
			writeU32(wav, 44100)
			writeU32(wav, 44100*4)
			writeU16(wav, 4)
			writeU16(wav, 32)
			wav.WriteString("data")
			writeU32(wav, frames*4)
			for i := 0; i < frames; i++ {
				sample := float32(0.5 * math.Sin(2*math.Pi*440*float64(i)/44100))
				if i == 1000 {
					sample = tc.sample
				}
				writeU32(wav, math.Float32bits(sample))
			}

			output := filepath.Join(t.TempDir(), "loudness.png")
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			exit := run([]string{
				"--viz", "loudness", "--window", "256", "--hop", "128",
				"--width", "64", "--height", "32", "--output", output, "-",
			}, wav, stdout, stderr)
			if !tc.valid {
				if exit != 1 || !strings.Contains(stderr.String(), "non-finite loudness sample") {
					t.Fatalf("exit %d stderr=%q, want non-finite sample error", exit, stderr.String())
				}
				if _, err := os.Stat(output); !os.IsNotExist(err) {
					t.Fatalf("unexpected output file: %v", err)
				}
				return
			}
			if exit != 0 {
				t.Fatalf("exit %d stderr=%s", exit, stderr.String())
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 32 || flatImage(img) {
				t.Fatal("expected a non-flat 64 by 32 image")
			}
		})
	}
}

func TestResolveVersion(t *testing.T) {
	tests := []struct {
		name     string
		injected string
		module   string
		want     string
	}{
		{name: "linker override", injected: "v1.2.3", module: "v9.9.9", want: "v1.2.3"},
		{name: "module version", injected: "dev", module: "v0.1.2", want: "v0.1.2"},
		{name: "development build", injected: "dev", module: "(devel)", want: "dev"},
		{name: "empty metadata", want: "dev"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			info := &debug.BuildInfo{Main: debug.Module{Version: tt.module}}
			if got := resolveVersion(tt.injected, info); got != tt.want {
				t.Fatalf("resolveVersion(%q, %q) = %q, want %q", tt.injected, tt.module, got, tt.want)
			}
		})
	}
}

func TestRunHelp(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--help"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d", exit)
	}
	if stdout.String() == "" && stderr.String() == "" {
		t.Fatalf("expected help output")
	}
	if !bytes.Contains(stdout.Bytes(), []byte("palette style:")) || !bytes.Contains(stdout.Bytes(), []byte("claw")) {
		t.Fatalf("expected palette help to list claw")
	}
	if bytes.Contains(stdout.Bytes(), []byte("clawd")) {
		t.Fatalf("expected palette help to hide legacy clawd alias")
	}
	if !bytes.Contains(stdout.Bytes(), []byte("ffmpeg-timeout")) {
		t.Fatalf("expected help to list ffmpeg-timeout")
	}
}

func TestRunInvalidWindow(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--window", "1000", "-"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
	if stderr.String() == "" {
		t.Fatalf("expected stderr usage")
	}
}

func TestRunUnknownFlag(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--nope"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
	if stderr.String() == "" {
		t.Fatalf("expected stderr output")
	}
}

func TestRunBadFormat(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "gif", "-"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunBadFreqRange(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--min-freq", "100", "--max-freq", "50", "-"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunUnknownStyle(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--style", "nope", "-"}, bytes.NewReader(makeWAV([]int16{0, 1}, 44100, 1)), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunUnknownStyleBeforeDecode(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--style", "nope", "missing.wav"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit before decode, got %d stderr=%s", exit, stderr.String())
	}
	if bytes.Contains(stderr.Bytes(), []byte("no such file")) {
		t.Fatalf("decoded input before rejecting style: %s", stderr.String())
	}
}

func TestRunUnknownViz(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--viz", "nope", "-"}, bytes.NewReader(makeWAV([]int16{0, 1}, 44100, 1)), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunUnknownVizBeforeDecode(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--viz", "nope", "missing.wav"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit before decode, got %d stderr=%s", exit, stderr.String())
	}
	if bytes.Contains(stderr.Bytes(), []byte("no such file")) {
		t.Fatalf("decoded input before rejecting viz: %s", stderr.String())
	}
}

func TestRunBadSize(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--width", "0", "-"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunBadWindowZero(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--window", "0", "-"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunBadHopZero(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--hop", "0", "-"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunNegativeStart(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--start=-1", "-"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
}

func TestRunMissingFile(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"nope.wav"}, bytes.NewReader(nil), stdout, stderr)
	if exit != 1 {
		t.Fatalf("expected error exit, got %d", exit)
	}
	if stderr.String() == "" {
		t.Fatalf("expected stderr output")
	}
}

func TestRunMissingInput(t *testing.T) {
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{}, bytes.NewReader(nil), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d", exit)
	}
	if stderr.String() == "" {
		t.Fatalf("expected stderr output")
	}
}

func TestRunNoSamplesDecoded(t *testing.T) {
	wav := makeWAV([]int16{}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 1 {
		t.Fatalf("expected error exit, got %d", exit)
	}
	if !bytes.Contains(stderr.Bytes(), []byte("no samples")) {
		t.Fatalf("expected no samples error")
	}
}

func TestRunSliceError(t *testing.T) {
	wav := makeWAV([]int16{0, 1, -1, 0}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--start", "2", "--duration", "1", "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 1 {
		t.Fatalf("expected error exit, got %d", exit)
	}
}

func TestRunSliceVerbose(t *testing.T) {
	samples := make([]int16, 44100)
	wav := makeWAV(samples, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--verbose", "--start", "0", "--duration", "0.2", "--output", "-", "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("slice:")) {
		t.Fatalf("expected slice output")
	}
}

func TestRunStyleAffectsOutput(t *testing.T) {
	wav := makeWAV(genSineMixSamples(44100), 44100, 1)
	outClassic := runToBytes(t, wav, "classic")
	outMagma := runToBytes(t, wav, "magma")
	if bytes.Equal(outClassic, outMagma) {
		t.Fatalf("expected different output for different styles")
	}
}

func TestRunMultiVizLayout(t *testing.T) {
	wav := makeWAV(genSineMixSamples(44100), 44100, 1)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "multi.jpg")

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{
		"--viz", "spectrogram",
		"--viz", "chroma",
		"--width", "400",
		"--height", "200",
		"--output", outPath,
		"-",
	}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	file, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer func() { _ = file.Close() }()
	img, _, err := image.Decode(file)
	if err != nil {
		t.Fatalf("decode image: %v", err)
	}
	if img.Bounds().Dx() != 400 || img.Bounds().Dy() != 200 {
		t.Fatalf("size mismatch")
	}
	if flatImage(img) {
		t.Fatalf("image appears flat")
	}
}

func TestRunVizCommaSeparated(t *testing.T) {
	wav := makeWAV(genSineMixSamples(44100), 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{
		"--viz", "spectrogram,mel",
		"--format", "png",
		"--output", "-",
		"-",
	}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected output")
	}
	if _, err := png.Decode(bytes.NewReader(stdout.Bytes())); err != nil {
		t.Fatalf("decode png: %v", err)
	}
}

func TestGridLayout(t *testing.T) {
	grid, err := gridLayout(3, 300, 200, 10)
	if err != nil {
		t.Fatalf("gridLayout: %v", err)
	}
	if grid.CellWidth <= 0 || grid.CellHeight <= 0 {
		t.Fatalf("invalid cell size")
	}
	if grid.Cols*grid.Rows < 3 {
		t.Fatalf("grid too small")
	}
}

func TestGridLayoutTooSmall(t *testing.T) {
	if _, err := gridLayout(4, 9, 9, 8); err == nil {
		t.Fatalf("expected error")
	}
}

func TestGridLayoutDefaults(t *testing.T) {
	grid, err := gridLayout(0, 100, 50, 5)
	if err != nil {
		t.Fatalf("gridLayout default: %v", err)
	}
	if grid.Cols < 1 || grid.Rows < 1 {
		t.Fatalf("invalid grid defaults")
	}
}

func TestGridLayoutInvalidSize(t *testing.T) {
	if _, err := gridLayout(1, 0, 10, 0); err == nil {
		t.Fatalf("expected error")
	}
}

func TestRunFormatJPEGStdout(t *testing.T) {
	wav := makeWAV([]int16{0, 1000, -1000, 0}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "jpeg", "--output", "-", "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, _, err := image.Decode(bytes.NewReader(stdout.Bytes())); err != nil {
		t.Fatalf("decode jpeg: %v", err)
	}
}

func TestRunOutputDefaultFromStdin(t *testing.T) {
	tmp := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	wav := makeWAV([]int16{0, 1, -1, 0}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(tmp, "songsee.jpg")); err != nil {
		t.Fatalf("expected default output: %v", err)
	}
}

func TestRunOutputAppendExtension(t *testing.T) {
	wav := makeWAV([]int16{0, 1, -1, 0}, 44100, 1)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "spectro")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--output", outPath, "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(outPath + ".jpg"); err != nil {
		t.Fatalf("expected appended output: %v", err)
	}
}

func TestRunOutputNoExtWithFormatFlag(t *testing.T) {
	wav := makeWAV([]int16{0, 1, -1, 0}, 44100, 1)
	outDir := t.TempDir()
	outPath := filepath.Join(outDir, "spectro")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "png", "--output", outPath, "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output without extension: %v", err)
	}
}

func TestRunOutputStdout(t *testing.T) {
	wav := makeWAV([]int16{0, 1000, -1000, 0, 500, -500}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{
		"--format", "png",
		"--output", "-",
		"-",
	}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if stdout.Len() == 0 {
		t.Fatalf("expected image bytes on stdout")
	}
	if _, err := png.Decode(bytes.NewReader(stdout.Bytes())); err != nil {
		t.Fatalf("decode stdout png: %v", err)
	}
}

func TestRunOutputStdoutDefaultFormat(t *testing.T) {
	tmp := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	wav := makeWAV([]int16{0, 1000, -1000, 0}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--output", "-", "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, _, err := image.Decode(bytes.NewReader(stdout.Bytes())); err != nil {
		t.Fatalf("decode stdout image: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, "-.jpg")); err == nil {
		t.Fatalf("unexpected file created")
	}
}

func TestRunOutputAuto(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "png", input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	outPath := filepath.Join(dir, "input.png")
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestRunOutputExtOverride(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "out.png")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--output", output, input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestRunOutputAppendDefault(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "out")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--output", output, input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(output + ".jpg"); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestRunOutputJpgExt(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "out.jpg")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--output", output, input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestRunRejectsNegativeFFmpegTimeout(t *testing.T) {
	wav := makeWAV([]int16{0, 1, -1, 0}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--ffmpeg-timeout=-1s", "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 2 {
		t.Fatalf("expected usage exit, got %d stderr=%s", exit, stderr.String())
	}
	if !strings.Contains(stderr.String(), "--ffmpeg-timeout must be >= 0") {
		t.Fatalf("want timeout validation error, got %q", stderr.String())
	}
}

func TestRunFFmpegTimeoutFlag(t *testing.T) {
	dir := t.TempDir()
	ffmpeg := filepath.Join(dir, "ffmpeg")
	if err := os.WriteFile(ffmpeg, []byte("#!/bin/sh\nexec /bin/sleep 60\n"), 0o755); err != nil {
		t.Fatalf("write ffmpeg: %v", err)
	}
	input := filepath.Join(dir, "input.opus")
	if err := os.WriteFile(input, []byte("not-wav-or-mp3"), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	start := time.Now()
	exit := run([]string{
		"--ffmpeg", ffmpeg,
		"--ffmpeg-timeout", "200ms",
		"--output", filepath.Join(dir, "out.jpg"),
		input,
	}, bytes.NewReader(nil), stdout, stderr)
	elapsed := time.Since(start)
	if exit != 1 {
		t.Fatalf("expected error exit, got %d stderr=%s", exit, stderr.String())
	}
	if elapsed > 3*time.Second {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
	if !strings.Contains(strings.ToLower(stderr.String()), "timed out") &&
		!strings.Contains(strings.ToLower(stderr.String()), "deadline") {
		t.Fatalf("want timeout error on stderr, got %q", stderr.String())
	}
}

func TestRunWriteImageError(t *testing.T) {
	wav := makeWAV([]int16{0, 1000, -1000, 0}, 44100, 1)
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--output", "/nope/dir/out.jpg", "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 1 {
		t.Fatalf("expected error exit, got %d", exit)
	}
}

func TestRunFormatFlagKeepsOutput(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "customout")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "png", "--output", output, input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestRunQuiet(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "out.jpg")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--quiet", "--output", output, input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if stdout.String() != "" {
		t.Fatalf("expected quiet stdout")
	}
}

func TestDie(t *testing.T) {
	stderr := &bytes.Buffer{}
	if code := die(stderr, errSentinel{}); code != 1 {
		t.Fatalf("expected code 1")
	}
	if stderr.String() == "" {
		t.Fatalf("expected stderr output")
	}
}

func TestDieUsageNoContext(t *testing.T) {
	stderr := &bytes.Buffer{}
	if code := dieUsage(stderr, nil, "nope"); code != 2 {
		t.Fatalf("expected code 2")
	}
	if stderr.String() == "" {
		t.Fatalf("expected stderr output")
	}
}

type errSentinel struct{}

func (errSentinel) Error() string { return "boom" }

func TestRunInputDashDefaultOutput(t *testing.T) {
	tmp := t.TempDir()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	if err := os.Chdir(tmp); err != nil {
		t.Fatalf("Chdir: %v", err)
	}
	t.Cleanup(func() { _ = os.Chdir(cwd) })

	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "png", "-"}, bytes.NewReader(makeWAV([]int16{0, 1, -1}, 44100, 1)), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(filepath.Join(tmp, "songsee.png")); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestRunFormatJPEG(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "out")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "jpeg", "--output", output, input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("missing output: %v", err)
	}
}

func TestWriteImageUnknownFormat(t *testing.T) {
	buf := &bytes.Buffer{}
	err := writeImage("-", "gif", image.NewRGBA(image.Rect(0, 0, 1, 1)), buf)
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestWriteImagePNGAndJPG(t *testing.T) {
	dir := t.TempDir()
	pngPath := filepath.Join(dir, "out.png")
	jpgPath := filepath.Join(dir, "out.jpg")
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	if err := writeImage(pngPath, "png", img, &bytes.Buffer{}); err != nil {
		t.Fatalf("write png: %v", err)
	}
	if err := writeImage(jpgPath, "jpg", img, &bytes.Buffer{}); err != nil {
		t.Fatalf("write jpg: %v", err)
	}
	if _, err := os.Stat(pngPath); err != nil {
		t.Fatalf("missing png: %v", err)
	}
	if _, err := os.Stat(jpgPath); err != nil {
		t.Fatalf("missing jpg: %v", err)
	}
}

func TestRunVerbose(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.wav")
	if err := os.WriteFile(input, makeWAV([]int16{0, 1, -1, 0}, 44100, 1), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	output := filepath.Join(dir, "out.jpg")
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--verbose", "--output", output, input}, bytes.NewReader(nil), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	if !bytes.Contains(stderr.Bytes(), []byte("decoded:")) {
		t.Fatalf("expected verbose output")
	}
}

func TestIsPowerOfTwo(t *testing.T) {
	if !isPowerOfTwo(8) {
		t.Fatalf("expected power of two")
	}
	if isPowerOfTwo(0) {
		t.Fatalf("unexpected power of two")
	}
}

func TestHasFlag(t *testing.T) {
	args := []string{"--format", "png", "--style=magma"}
	if !hasFlag(args, "--format") {
		t.Fatalf("expected format flag")
	}
	if !hasFlag(args, "--style") {
		t.Fatalf("expected style flag")
	}
	if hasFlag(args, "--nope") {
		t.Fatalf("unexpected flag")
	}
}

func testdataPath(t *testing.T, name string) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	root := filepath.Dir(filepath.Dir(wd))
	path := filepath.Join(root, "testdata", name)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("missing testdata: %v", err)
	}
	return path
}

func flatImage(img image.Image) bool {
	bounds := img.Bounds()
	minLum := uint32(0xFFFFFFFF)
	maxLum := uint32(0)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := img.At(x, y).RGBA()
			lum := (r + g + b) / 3
			if lum < minLum {
				minLum = lum
			}
			if lum > maxLum {
				maxLum = lum
			}
		}
	}
	return maxLum-minLum < 1000
}

func makeWAV(samples []int16, sampleRate, channels int) []byte {
	if channels < 1 {
		channels = 1
	}
	dataLen := len(samples) * 2
	riffSize := 4 + (8 + 16) + (8 + dataLen)

	buf := &bytes.Buffer{}
	buf.WriteString("RIFF")
	writeU32(buf, uint32(riffSize))
	buf.WriteString("WAVE")

	buf.WriteString("fmt ")
	writeU32(buf, 16)
	writeU16(buf, 1)
	writeU16(buf, uint16(channels))
	writeU32(buf, uint32(sampleRate))
	byteRate := sampleRate * channels * 2
	writeU32(buf, uint32(byteRate))
	blockAlign := channels * 2
	writeU16(buf, uint16(blockAlign))
	writeU16(buf, 16)

	buf.WriteString("data")
	writeU32(buf, uint32(dataLen))
	for _, s := range samples {
		writeU16(buf, uint16(s))
	}

	return buf.Bytes()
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

func runToBytes(t *testing.T, wav []byte, style string) []byte {
	t.Helper()
	stdout := &bytes.Buffer{}
	stderr := &bytes.Buffer{}
	exit := run([]string{"--format", "png", "--style", style, "--output", "-", "-"}, bytes.NewReader(wav), stdout, stderr)
	if exit != 0 {
		t.Fatalf("exit %d stderr=%s", exit, stderr.String())
	}
	return stdout.Bytes()
}

func genSineMixSamples(n int) []int16 {
	out := make([]int16, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n)
		v := 0.5*math.Sin(2*math.Pi*440*t) + 0.4*math.Sin(2*math.Pi*880*t)
		out[i] = int16(v * 15000)
	}
	return out
}

func TestRunRejectsNonFiniteSliceBeforeDecode(t *testing.T) {
	for _, flag := range []string{"--start", "--duration"} {
		for _, value := range []string{"NaN", "+Inf", "-Inf"} {
			t.Run(flag+"="+value, func(t *testing.T) {
				stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
				exit := run([]string{flag + "=" + value, "missing.wav"}, bytes.NewReader(nil), stdout, stderr)
				if exit != 2 || !strings.Contains(stderr.String(), "finite") {
					t.Fatalf("expected usage error for non-finite time, got %d: %s", exit, stderr.String())
				}
			})
		}
	}
}

func TestRunLargeSliceBounds(t *testing.T) {
	wav := makeWAV([]int16{0, 1000, -1000, 0}, 10, 1)
	for _, tt := range []struct {
		flag     string
		wantExit int
	}{
		{"--start=1e20", 1},
		{"--duration=1e20", 0},
	} {
		t.Run(tt.flag, func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			exit := run([]string{"--start=0.1", tt.flag, "--width=16", "--height=16", "--format=png", "-o", "-", "-"}, bytes.NewReader(wav), stdout, stderr)
			if exit != tt.wantExit {
				t.Fatalf("exit %d, want %d: %s", exit, tt.wantExit, stderr.String())
			}
			if exit == 0 {
				if _, err := png.Decode(stdout); err != nil {
					t.Fatalf("decode output: %v", err)
				}
			} else if !strings.Contains(stderr.String(), "start beyond end") {
				t.Fatalf("unexpected error: %s", stderr.String())
			}
		})
	}
}

func TestRunDefaultOutputMixedCaseExtension(t *testing.T) {
	for _, name := range []string{"Track.WAV", "Track.WaV", "Track.wav"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			input := filepath.Join(dir, name)
			if err := os.WriteFile(input, makeWAV([]int16{0, 1000, -1000, 0}, 44100, 1), 0o644); err != nil {
				t.Fatal(err)
			}
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			exit := run([]string{input, "--format=png", "--width=16", "--height=16"}, bytes.NewReader(nil), stdout, stderr)
			if exit != 0 {
				t.Fatalf("exit %d: %s", exit, stderr.String())
			}
			output := filepath.Join(dir, "Track.png")
			if stdout.String() != output+"\n" {
				t.Fatalf("output = %q, want %q", stdout.String(), output+"\n")
			}
			data, err := os.ReadFile(output)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := png.Decode(bytes.NewReader(data)); err != nil {
				t.Fatalf("decode output: %v", err)
			}
		})
	}
}

func TestRunRejectsInvalidFreqAndSampleRateBeforeDecode(t *testing.T) {
	for _, flag := range []string{"--min-freq", "--max-freq"} {
		for _, value := range []string{"NaN", "+Inf", "-Inf", "-10"} {
			t.Run(flag+"="+value, func(t *testing.T) {
				stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
				exit := run([]string{flag + "=" + value, "missing.wav"}, bytes.NewReader(nil), stdout, stderr)
				if exit != 2 || !strings.Contains(stderr.String(), "finite") {
					t.Fatalf("expected usage error for invalid frequency, got %d: %s", exit, stderr.String())
				}
			})
		}
	}
	for _, value := range []string{"0", "-44100"} {
		t.Run("--sample-rate="+value, func(t *testing.T) {
			stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
			exit := run([]string{"--sample-rate=" + value, "missing.wav"}, bytes.NewReader(nil), stdout, stderr)
			if exit != 2 || !strings.Contains(stderr.String(), "--sample-rate") {
				t.Fatalf("expected usage error for invalid sample rate, got %d: %s", exit, stderr.String())
			}
		})
	}
}
