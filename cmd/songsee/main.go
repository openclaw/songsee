// Package main provides the songsee CLI entrypoint.
package main

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/alecthomas/kong"
	"github.com/steipete/songsee/internal/audio"
	"github.com/steipete/songsee/internal/render"
	"github.com/steipete/songsee/internal/viz"
)

var version = "dev"

type cli struct {
	Input         pathValue        `arg:"" help:"file path or '-' for stdin"`
	Output        pathValue        `short:"o" placeholder:"STRING" help:"output image path"`
	Format        string           `help:"output format: jpg or png" default:"jpg"`
	Width         int              `help:"output width in pixels" default:"1920"`
	Height        int              `help:"output height in pixels" default:"1080"`
	WindowSize    int              `name:"window" help:"FFT window size in samples" default:"2048"`
	HopSize       int              `name:"hop" help:"hop size in samples" default:"512"`
	MinFreq       float64          `name:"min-freq" help:"minimum frequency in Hz"`
	MaxFreq       float64          `name:"max-freq" help:"maximum frequency in Hz (0 = Nyquist)"`
	StartSec      float64          `name:"start" help:"start time in seconds"`
	Duration      float64          `name:"duration" help:"duration in seconds (0 = full)"`
	SampleRate    int              `name:"sample-rate" help:"ffmpeg output sample rate" default:"44100"`
	Style         string           `help:"palette style: ${styles}" default:"classic"`
	Viz           []string         `name:"viz" sep:"none" placeholder:"VIZ,..." help:"visualizations (repeatable or comma-separated): ${viz}"`
	FFmpegPath    pathValue        `name:"ffmpeg" placeholder:"STRING" help:"path to ffmpeg binary"`
	FFmpegTimeout time.Duration    `name:"ffmpeg-timeout" help:"optional ffmpeg fallback deadline (0 = none)" default:"0s"`
	Quiet         bool             `short:"q" help:"suppress stdout output"`
	Verbose       bool             `short:"v" help:"verbose stderr output"`
	Version       kong.VersionFlag `name:"version" help:"print version"`
}

type pathValue string

func (p *pathValue) UnmarshalText(text []byte) error {
	if strings.TrimSpace(string(text)) == "" {
		return errors.New("path must not be blank")
	}
	*p = pathValue(text)
	return nil
}

type exitPanic struct {
	code int
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	cfg := cli{}
	exitCode := -1

	parser, err := kong.New(&cfg,
		kong.Name("songsee"),
		kong.Description("generate spectral visualizations"),
		kong.Vars{"version": buildVersion(), "styles": render.PaletteHelp(), "viz": viz.KindsHelp()},
		kong.Writers(stdout, stderr),
		kong.Exit(func(code int) { panic(exitPanic{code: code}) }),
	)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "songsee:", err)
		return 1
	}

	var ctx *kong.Context
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				if exit, ok := recovered.(exitPanic); ok {
					exitCode = exit.code
					return
				}
				panic(recovered)
			}
		}()
		ctx, err = parser.Parse(args)
	}()
	if exitCode >= 0 {
		return exitCode
	}
	if err != nil {
		if parseErr, ok := err.(*kong.ParseError); ok {
			_, _ = fmt.Fprintln(stderr, "songsee:", parseErr)
			if parseErr.Context != nil {
				parseErr.Context.Stdout = stderr
				_ = parseErr.Context.PrintUsage(false)
			}
			return 2
		}
		_, _ = fmt.Fprintln(stderr, "songsee:", err)
		return 1
	}

	input := string(cfg.Input)
	if cfg.SampleRate <= 0 {
		return dieUsage(stderr, ctx, "--sample-rate must be > 0")
	}

	if !render.ValidFrequency(cfg.MinFreq) || !render.ValidFrequency(cfg.MaxFreq) {
		return dieUsage(stderr, ctx, "--min-freq and --max-freq must be finite and >= 0")
	}
	if cfg.MaxFreq > 0 && cfg.MaxFreq <= cfg.MinFreq {
		return dieUsage(stderr, ctx, "--max-freq must be > --min-freq")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return dieUsage(stderr, ctx, "--width and --height must be > 0")
	}
	if cfg.WindowSize <= 0 || cfg.HopSize <= 0 {
		return dieUsage(stderr, ctx, "--window and --hop must be > 0")
	}
	if !isPowerOfTwo(cfg.WindowSize) {
		return dieUsage(stderr, ctx, "--window must be a power of two")
	}
	if math.IsNaN(cfg.StartSec) || math.IsInf(cfg.StartSec, 0) || math.IsNaN(cfg.Duration) || math.IsInf(cfg.Duration, 0) || cfg.StartSec < 0 || cfg.Duration < 0 {
		return dieUsage(stderr, ctx, "--start and --duration must be finite and >= 0")
	}
	if cfg.FFmpegTimeout < 0 {
		return dieUsage(stderr, ctx, "--ffmpeg-timeout must be >= 0")
	}

	format := strings.ToLower(cfg.Format)
	if format != "jpg" && format != "jpeg" && format != "png" {
		return dieUsage(stderr, ctx, "--format must be jpg or png")
	}
	if format == "jpeg" {
		format = "jpg"
	}

	output := string(cfg.Output)
	if output == "" {
		if input == "-" {
			output = "songsee." + format
		} else {
			ext := filepath.Ext(input)
			base := strings.TrimSuffix(filepath.Base(input), ext)
			output = filepath.Join(filepath.Dir(input), base+"."+format)
		}
	} else if output != "-" {
		ext := strings.ToLower(filepath.Ext(output))
		switch ext {
		case ".png":
			format = "png"
		case ".jpg", ".jpeg":
			format = "jpg"
		default:
			if !slices.ContainsFunc(ctx.Path, func(p *kong.Path) bool { return p.Flag != nil && p.Flag.Name == "format" }) {
				output = output + "." + format
			}
		}
	}

	style := strings.ToLower(strings.TrimSpace(cfg.Style))
	palette, err := render.PaletteByName(style)
	if err != nil {
		return dieUsage(stderr, ctx, "unknown style")
	}

	vizList, err := viz.ParseList(cfg.Viz)
	if err != nil {
		return dieUsage(stderr, ctx, err.Error())
	}

	if cfg.Verbose {
		_, _ = fmt.Fprintf(stderr, "input: %s\n", input)
		_, _ = fmt.Fprintf(stderr, "output: %s (%s)\n", output, format)
	}

	opts := audio.Options{
		SampleRate:    cfg.SampleRate,
		FFmpegPath:    string(cfg.FFmpegPath),
		FFmpegTimeout: cfg.FFmpegTimeout,
	}
	var pcm audio.Audio
	var source os.FileInfo
	if input == "-" {
		if f, ok := stdin.(*os.File); ok {
			source, err = f.Stat()
			if err != nil {
				return die(stderr, err)
			}
		}
		pcm, err = audio.DecodeReader(stdin, opts)
	} else {
		source, err = os.Stat(input)
		if err != nil {
			return die(stderr, err)
		}
		pcm, err = audio.DecodeFile(input, opts)
	}
	if err != nil {
		return die(stderr, err)
	}
	if len(pcm.Samples) == 0 {
		return die(stderr, errors.New("no samples decoded"))
	}
	if cfg.Verbose {
		_, _ = fmt.Fprintf(stderr, "decoded: %d samples @ %d Hz\n", len(pcm.Samples), pcm.SampleRate)
	}
	if cfg.StartSec > 0 || cfg.Duration > 0 {
		pcm, err = audio.Slice(pcm, cfg.StartSec, cfg.Duration)
		if err != nil {
			return die(stderr, err)
		}
		if cfg.Verbose {
			_, _ = fmt.Fprintf(stderr, "slice: %0.2fs + %0.2fs => %d samples\n", cfg.StartSec, cfg.Duration, len(pcm.Samples))
		}
	}

	layout, err := gridLayout(len(vizList), cfg.Width, cfg.Height, 8)
	if err != nil {
		return dieUsage(stderr, ctx, err.Error())
	}

	ctxViz := viz.NewContext(pcm.Samples, pcm.SampleRate, cfg.WindowSize, cfg.HopSize)
	panels := make([]render.Panel, 0, len(vizList))
	for i, kind := range vizList {
		panel, err := viz.Render(kind, ctxViz, viz.RenderOptions{
			Width:   layout.CellWidth,
			Height:  layout.CellHeight,
			Palette: palette,
			MinFreq: cfg.MinFreq,
			MaxFreq: cfg.MaxFreq,
		})
		if err != nil {
			return die(stderr, err)
		}
		x := (i % layout.Cols) * (layout.CellWidth + layout.Gap)
		y := (i / layout.Cols) * (layout.CellHeight + layout.Gap)
		panels = append(panels, render.Panel{Image: panel, X: x, Y: y})
	}
	img, err := render.Compose(layout.Width, layout.Height, panels, color.RGBA{0, 0, 0, 255})
	if err != nil {
		return die(stderr, err)
	}

	if err := writeImage(output, format, img, stdout, source); err != nil {
		return die(stderr, err)
	}

	if output != "-" && !cfg.Quiet {
		_, _ = fmt.Fprintln(stdout, output)
	}
	return 0
}

func buildVersion() string {
	info, _ := debug.ReadBuildInfo()
	return resolveVersion(version, info)
}

func resolveVersion(injected string, info *debug.BuildInfo) string {
	if injected != "" && injected != "dev" {
		return injected
	}
	if info != nil && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	if injected != "" {
		return injected
	}
	return "dev"
}

type grid struct {
	Cols       int
	Rows       int
	CellWidth  int
	CellHeight int
	Gap        int
	Width      int
	Height     int
}

func gridLayout(count, width, height, gap int) (grid, error) {
	if count <= 0 {
		count = 1
	}
	if width <= 0 || height <= 0 {
		return grid{}, fmt.Errorf("invalid output size")
	}
	cols := int(math.Ceil(math.Sqrt(float64(count))))
	if cols < 1 {
		cols = 1
	}
	rows := int(math.Ceil(float64(count) / float64(cols)))
	cellWidth := (width - gap*(cols-1)) / cols
	cellHeight := (height - gap*(rows-1)) / rows
	if cellWidth <= 0 || cellHeight <= 0 {
		return grid{}, fmt.Errorf("output too small for %d panels", count)
	}
	return grid{
		Cols:       cols,
		Rows:       rows,
		CellWidth:  cellWidth,
		CellHeight: cellHeight,
		Gap:        gap,
		Width:      width,
		Height:     height,
	}, nil
}

func writeImage(path, format string, img image.Image, stdout io.Writer, source os.FileInfo) error {
	var out io.Writer
	if path == "-" {
		out = stdout
	} else {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o666)
		if err != nil {
			return err
		}
		defer func() { _ = file.Close() }()
		// Check the open file before truncation so links cannot overwrite the audio.
		dest, err := file.Stat()
		if err != nil {
			return err
		}
		if source != nil && os.SameFile(source, dest) {
			return errors.New("output would overwrite the input audio")
		}
		if dest.Mode().IsRegular() {
			if err := file.Truncate(0); err != nil {
				return err
			}
		}
		out = file
	}

	switch format {
	case "png":
		return png.Encode(out, img)
	case "jpg":
		return jpeg.Encode(out, img, &jpeg.Options{Quality: 95})
	default:
		return fmt.Errorf("unknown format %s", format)
	}
}

func die(stderr io.Writer, err error) int {
	_, _ = fmt.Fprintln(stderr, "songsee:", err)
	return 1
}

func dieUsage(stderr io.Writer, ctx *kong.Context, msg string) int {
	_, _ = fmt.Fprintln(stderr, "songsee:", msg)
	if ctx != nil {
		ctx.Stdout = stderr
		_ = ctx.PrintUsage(false)
	}
	return 2
}

func isPowerOfTwo(v int) bool {
	return v > 0 && (v&(v-1)) == 0
}
