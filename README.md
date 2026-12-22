# songsee

Render a spectrogram or combine nine audio visualizations in one PNG or JPEG. Songsee decodes WAV and MP3 in Go and uses ffmpeg for other formats.

![Nine visualization modes](example.png)

## Install

```bash
brew install steipete/tap/songsee
```

```bash
go install github.com/steipete/songsee/cmd/songsee@latest
```

To build the Docker image with ffmpeg, run the following from the repository root.

```bash
docker build -t songsee .
docker run --rm -v "$PWD:/input:ro" -v "$PWD/out:/output" songsee /input/track.mp3 --output /output/track.png
```

## Quick Start

```bash
# Basic spectrogram
songsee track.mp3

# Mel spectrogram with magma palette
songsee track.mp3 --viz mel --style magma

# All 9 modes combined
songsee track.mp3 --viz spectrogram,mel,chroma,hpss,selfsim,loudness,tempogram,mfcc,flux

# Custom output
songsee track.mp3 --viz hpss,chroma --style inferno -o viz.png --width 2560 --height 1440
```

Omit `--output` for the default image name. Explicit paths and visualization names must be nonblank. A named output cannot point to the input audio, even through a link.

## Visualization Modes

| Mode | Description |
|------|-------------|
| `spectrogram` | Time × frequency magnitude |
| `mel` | Perceptual frequency scale |
| `chroma` | 12-bin pitch class |
| `hpss` | Harmonic vs percussive separation |
| `selfsim` | Self-similarity matrix |
| `loudness` | Volume over time |
| `tempogram` | Tempo variation |
| `mfcc` | Timbre fingerprint |
| `flux` | Spectral change detection |

## Palettes

`classic` · `magma` · `inferno` · `viridis` · `gray` · `claw`

## Reference

Run `songsee --help` for all flags. See the [CLI reference](docs/cli.md) for defaults and [rendering guide](docs/rendering.md) for file naming, grid layout, and batch examples.
