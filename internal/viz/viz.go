// Package viz builds visualization panels from audio features.
package viz

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/steipete/songsee/internal/dsp"
	"github.com/steipete/songsee/internal/render"
)

// Kind names a visualization.
type Kind string

const (
	Spectrogram Kind = "spectrogram"
	Mel         Kind = "mel"
	Chroma      Kind = "chroma"
	HPSS        Kind = "hpss"
	SelfSim     Kind = "selfsim"
	Loudness    Kind = "loudness"
	Tempogram   Kind = "tempogram"
	MFCC        Kind = "mfcc"
	Flux        Kind = "flux"
)

var kindNames = []string{
	string(Spectrogram),
	string(Mel),
	string(Chroma),
	string(HPSS),
	string(SelfSim),
	string(Loudness),
	string(Tempogram),
	string(MFCC),
	string(Flux),
}

// ParseList normalizes a list of viz names, allowing comma-separated values.
func ParseList(raw []string) ([]Kind, error) {
	out := make([]Kind, 0, len(raw))
	for _, entry := range raw {
		for part := range strings.SplitSeq(entry, ",") {
			name := strings.ToLower(strings.TrimSpace(part))
			if name == "" {
				return nil, fmt.Errorf("--viz requires a non-empty visualization name")
			}
			kind := Kind(name)
			if !slices.Contains(kindNames, name) {
				return nil, fmt.Errorf("unknown viz: %s", name)
			}
			if !slices.Contains(out, kind) {
				out = append(out, kind)
			}
		}
	}
	if len(out) == 0 {
		return []Kind{Spectrogram}, nil
	}
	return out, nil
}

// KindsHelp returns the supported viz list in deterministic order.
func KindsHelp() string {
	return strings.Join(kindNames, ", ")
}

// Context holds shared analysis data for multiple visualizations.
type Context struct {
	Samples []float64
	Spec    dsp.Spectrogram
	power   []float64
}

// NewContext analyzes the samples and prepares the base spectrogram.
func NewContext(samples []float64, sampleRate, windowSize, hopSize int) *Context {
	spec := dsp.ComputeSpectrogram(samples, sampleRate, windowSize, hopSize)
	return &Context{
		Samples: samples,
		Spec:    spec,
	}
}

// Power returns cached linear power for the spectrogram.
func (c *Context) Power() []float64 {
	if c.power == nil {
		c.power = dsp.SpectrogramPower(&c.Spec)
	}
	return c.power
}

// RenderOptions configures a visualization render.
type RenderOptions struct {
	Width   int
	Height  int
	Palette render.Palette
	MinFreq float64
	MaxFreq float64
}

// Render builds a visualization panel image for the given kind.
func Render(kind Kind, ctx *Context, opts RenderOptions) (*image.RGBA, error) {
	switch kind {
	case Spectrogram:
		minDB, maxDB := percentileRange(ctx.Spec.Values, 0.05, 0.98)
		return render.Spectrogram(&ctx.Spec, render.Options{
			Width:   opts.Width,
			Height:  opts.Height,
			MinFreq: opts.MinFreq,
			MaxFreq: opts.MaxFreq,
			Palette: opts.Palette,
			MinDB:   minDB,
			MaxDB:   maxDB,
			ClampDB: true,
		})
	case Mel:
		mel := dsp.MelSpectrogramFromPower(&ctx.Spec, ctx.Power(), 0, opts.MinFreq, opts.MaxFreq)
		return opts.heatmap(&mel, 0.05, true)
	case Chroma:
		chroma := dsp.ChromaFromPower(&ctx.Spec, ctx.Power())
		return opts.heatmap(&chroma, 0.10, true)
	case MFCC:
		mfcc := dsp.MFCCFromPower(&ctx.Spec, ctx.Power(), 0, 0, opts.MinFreq, opts.MaxFreq)
		return opts.heatmap(&mfcc, 0.05, true)
	case HPSS:
		return renderHPSS(ctx, opts)
	case SelfSim:
		chroma := dsp.ChromaFromPower(&ctx.Spec, ctx.Power())
		self := dsp.SelfSimilarity(chroma, 200)
		applyGamma(&self, 1.4)
		return opts.heatmap(&self, 0.10, false)
	case Tempogram:
		temp := dsp.Tempogram(&ctx.Spec, 30, 240, 256)
		return opts.heatmap(&temp, 0.05, true)
	case Loudness:
		return opts.curve(dsp.RMSFrames(ctx.Samples, ctx.Spec.WindowSize, ctx.Spec.HopSize))
	case Flux:
		return opts.curve(dsp.SpectralFlux(&ctx.Spec))
	default:
		return nil, fmt.Errorf("unknown viz: %s", kind)
	}
}

func (opts RenderOptions) heatmap(features *dsp.FeatureMap, low float64, flip bool) (*image.RGBA, error) {
	lo, hi := percentileRange(features.Values, low, 0.98)
	return render.Heatmap(features, render.HeatmapOptions{
		Width: opts.Width, Height: opts.Height, Palette: opts.Palette,
		Min: lo, Max: hi, Clamp: true, FlipVert: flip,
	})
}

func (opts RenderOptions) curve(values []float64) (*image.RGBA, error) {
	clamped := clampMax(values, percentileValue(values, 0.95))
	return render.Loudness(clamped, opts.Width, opts.Height, opts.Palette)
}

func renderHPSS(ctx *Context, opts RenderOptions) (*image.RGBA, error) {
	const gap = 4
	height := opts.Height
	half := (height - gap) / 2
	if half <= 0 {
		return nil, fmt.Errorf("invalid output size")
	}
	harm, perc := dsp.HPSS(&ctx.Spec, 9, 9)
	opts.Height = half
	top, err := opts.heatmap(&harm, 0.05, true)
	if err != nil {
		return nil, err
	}
	opts.Height = height - gap - half
	bottom, err := opts.heatmap(&perc, 0.05, true)
	if err != nil {
		return nil, err
	}
	return render.Compose(opts.Width, height, []render.Panel{
		{Image: top}, {Image: bottom, Y: half + gap},
	}, color.RGBA{A: 255})
}

const percentileSamples = 20_000

func percentileRange(values []float64, low, high float64) (minVal, maxVal float64) {
	sample := sampleValues(values, percentileSamples)
	if len(sample) == 0 {
		return 0, 1
	}
	slices.Sort(sample)
	lo := percentileIndex(sample, low)
	hi := percentileIndex(sample, high)
	minVal = sample[lo]
	maxVal = sample[hi]
	if maxVal <= minVal {
		maxVal = minVal + 1e-6
	}
	return minVal, maxVal
}

func percentileValue(values []float64, pct float64) float64 {
	sample := sampleValues(values, percentileSamples)
	if len(sample) == 0 {
		return 1
	}
	slices.Sort(sample)
	return sample[percentileIndex(sample, pct)]
}

func percentileIndex(values []float64, pct float64) int {
	if pct < 0 {
		pct = 0
	}
	if pct > 1 {
		pct = 1
	}
	return int(math.Round(pct * float64(len(values)-1)))
}

func sampleValues(values []float64, maxSamples int) []float64 {
	if len(values) == 0 || maxSamples <= 0 {
		return nil
	}
	if len(values) <= maxSamples {
		return slices.Clone(values)
	}
	stride := int(math.Ceil(float64(len(values)) / float64(maxSamples)))
	out := make([]float64, 0, maxSamples)
	for i := 0; i < len(values); i += stride {
		out = append(out, values[i])
	}
	return out
}

func clampMax(values []float64, maxVal float64) []float64 {
	if len(values) == 0 {
		return values
	}
	if maxVal <= 0 {
		maxVal = 1
	}
	out := make([]float64, len(values))
	for i, v := range values {
		if v > maxVal {
			v = maxVal
		}
		out[i] = v
	}
	return out
}

func applyGamma(mapIn *dsp.FeatureMap, gamma float64) {
	if mapIn == nil || len(mapIn.Values) == 0 {
		return
	}
	if gamma <= 0 {
		gamma = 1
	}
	mapIn.Min = math.Inf(1)
	mapIn.Max = math.Inf(-1)
	for i, v := range mapIn.Values {
		if v < 0 {
			continue
		}
		out := math.Pow(v, gamma)
		mapIn.Values[i] = out
		if out < mapIn.Min {
			mapIn.Min = out
		}
		if out > mapIn.Max {
			mapIn.Max = out
		}
	}
}
