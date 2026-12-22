package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestNonBlankArguments(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{""}, {" \t"}, {"missing.wav", "-o", ""}, {"missing.wav", "--output= "},
		{"missing.wav", "--ffmpeg="}, {"missing.wav", "--ffmpeg", "\t"},
		{"missing.wav", "--viz="}, {"missing.wav", "--viz", "mel", "--viz", ""},
		{"missing.wav", "--viz", "mel,,chroma"}, {"missing.wav", "--viz", "mel,"},
		{"missing.wav", "--sample-rate", "0"},
	} {
		var out, stderr bytes.Buffer
		if exit := run(args, nil, &out, &stderr); exit != 2 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "no such file") {
			t.Errorf("%q: want usage error before decode, got %d", args, exit)
		}
	}
}

func TestOutputCannotTruncateInput(t *testing.T) {
	for _, dst := range []string{"audio.wav", "hard.jpg", "symbolic.png", "-"} {
		t.Run(dst, func(t *testing.T) {
			t.Chdir(t.TempDir())
			wav := makeWAV([]int16{0, 1, -1, 0}, 44100, 1)
			if err := os.WriteFile("audio.wav", wav, 0o600); err != nil {
				t.Fatal(err)
			}
			input, output := "audio.wav", dst
			switch dst {
			case "hard.jpg":
				if err := os.Link(input, dst); err != nil {
					t.Fatal(err)
				}
			case "symbolic.png":
				if err := os.Symlink(input, dst); err != nil {
					t.Fatal(err)
				}
			case "-":
				input, output = "-", "audio.wav"
			}
			source, err := os.Open("audio.wav")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = source.Close() }()
			var out, stderr bytes.Buffer
			exit := run([]string{input, "--width=32", "--height=32", "--format=png", "-o", output}, source, &out, &stderr)
			data, err := os.ReadFile("audio.wav")
			if exit == 0 || out.Len() != 0 || !strings.Contains(stderr.String(), "input") || err != nil || !bytes.Equal(wav, data) {
				t.Fatalf("exit %d, error %q, preserved %v", exit, stderr.String(), bytes.Equal(wav, data))
			}
		})
	}
}

func TestFormatAfterTerminatorIsAnInputName(t *testing.T) {
	t.Chdir(t.TempDir())
	wav := makeWAV([]int16{0, 1, -1, 0}, 44100, 1)
	if err := os.WriteFile("--format", wav, 0o600); err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if exit := run([]string{"--width=32", "--height=32", "-o", "viz", "--", "--format"}, nil, &out, &stderr); exit != 0 || out.String() != "viz.jpg\n" {
		t.Fatalf("exit %d, output %q, error %q", exit, out.String(), stderr.String())
	}
}
