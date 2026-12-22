# Changelog

## 0.1.7 - Unreleased

## 0.1.6 - 2026-12-22

**Highlights:** Songsee now protects your audio when the output points to the original file, even through a symlink or hard link. It also catches invalid render options before decoding.

- Protect input audio from being overwritten through a matching output path, symlink or hard link.
- Reject blank paths, empty visualization entries and nonpositive sample rates before decoding. Treat `--format` after `--` as a literal filename.
- Wait seven days before Dependabot proposes new Go module and GitHub Actions versions.

## 0.1.5 - 2026-12-21

**Highlights:** Remove false bright bands from silent mel spectrograms, reject invalid frequency bounds before decoding, and patch CVE-2026-143945 in documentation builds. Thanks @joshavant for the Node.js fix.

- DSP: render collapsed mel bands and sub-floor power at a consistent silence floor, avoid spurious silent MFCC coefficients, and prevent zero-hop panics for small RMS windows. Thanks @vefose (#30).
- CLI: reject negative or non-finite frequency bounds before decoding while keeping zero as the Nyquist default for `--max-freq`. Thanks @vefose (#31).
- CI and Pages now build the documentation with Node.js 26.15.1. For local `make docs-site` builds on Node 26, use 26.15.1 or a later patched 26.x release for [CVE-2026-143945](https://nodejs.org/en/blog/vulnerability/december-2026-json-parse-vulnerability). The Go CLI does not require Node.js.
- Dependencies: update Kong to 1.17.0 and use the Go 1.27.5 toolchain while preserving Go 1.25 compatibility.
- Build: update the Docker runtime to Alpine 3.25, refresh pinned GitHub Actions, and use golangci-lint 2.16.0 and deadcode 0.54.0.

## 0.1.4 - 2026-12-05

**Highlights:** Cut HPSS rendering allocations by 80%, reject invalid loudness and flux values safely, and use patched Go, Node.js, and Alpine certificate packages.

- HPSS: reuse median buffers, select nine-point medians without sorting, and tile output writes, reducing allocations for a three-minute all-panel render from 3.18 GB to 639 MB with bit-exact output.
- Rendering: reject non-finite loudness and flux values before converting them to pixel coordinates, returning a clear error instead of drawing invalid curves. Thanks @SebTardif.
- Security: use patched Go 1.27.3 and Node.js 26.12.1 toolchains and upgrade Alpine certificate packages in Docker builds. Thanks @joshavant.
- Build and CI: update golangci-lint to 2.14.0 and the x/tools deadcode checker to 0.51.0.

## 0.1.3 - 2026-09-24

**Highlights:** Decode local audio paths reliably, reject incomplete WAV frames safely, and preserve accurate tempo timing on longer tracks.

- Decoding: reject incomplete WAV sample frames instead of silently dropping trailing audio, and validate sample rates and bit depths even for empty payloads.
- Slicing: reject non-finite times and bound sample indices before integer conversion, preventing oversized starts from panicking and large durations from overflowing instead of clamping to the remaining audio.
- Tempogram: preserve the original onset timing when limiting time columns, keeping tempo rows accurate on longer audio instead of shifting or averaging away beats.
- Decoding: treat local filenames containing colons as file paths in the ffmpeg fallback instead of interpreting them as URL protocols.
- Decoding: distinguish Layer III headers from raw ADTS AAC and MPEG Layer I/II so supported inputs reach ffmpeg instead of failing in the MP3 decoder.
- Output: strip uppercase and mixed-case input extensions when deriving the default image name, producing `TRACK.jpg` from `TRACK.WAV`.
- Docs: clarify output-extension precedence, explicit-format filenames, and automatic path-echo suppression when streaming to stdout.

## 0.1.2 - 2026-09-05

**Highlights:** Run Songsee in Docker with ffmpeg included, and get accurate version reporting from Go-installed builds.

- Docker: add a local image with bundled `ffmpeg` for batch and server rendering without host audio tooling.
- Decoding: reject truncated WAV format/data payloads before allocation or seeking, preserve complete large WAV files, and add an opt-in `--ffmpeg-timeout` with an unlimited default. Thanks @SebTardif.
- Install: make `go install ...@latest` builds report their tagged module version instead of `dev`.
- CLI: list the `claw` palette in `--help` and reject invalid `--style`/`--viz` values before decoding input.
- Palettes: rename `clawd` to `claw`; the old name remains accepted as a compatibility alias.
- Rendering: reduce per-pixel overhead in heatmap, spectrogram, and curve drawing.
- Docs: fix table-of-contents links for formatted and repeated headings, correct the install smoke-test fixture, and align the release checklist with automated Homebrew updates. Thanks @vincentkoc.
- Dependencies: update Kong to 1.16.1.
- Build and CI: update to Go 1.27, Node 26, Alpine 3.24, Dockerfile frontend 1.27, current analysis tools, and pinned GitHub Actions; add deadcode checks, docs tests, Docker smoke coverage, and restricted workflow token permissions. Thanks @vincentkoc.

## 0.1.1 - 2026-05-10

- New Claw style
- Docs: rewritten gogcli-style — plain-markdown pages for install, quickstart, visualizations, palettes, decoding, rendering, pipeline, and CLI; new custom static-site builder (`make docs-site`) and `pages.yml` workflow render songsee.sh with a sidebar nav, search, dark-mode toggle, and per-page TOC
- Source builds: `make` now injects the `git describe` version string
- Dependencies: updated Kong to 1.15.0

## 0.1.0 - 2026-01-02

- Spectrogram + feature panels (mel, chroma, hpss, selfsim, loudness, tempogram, mfcc, flux) with multi-panel grid
- Native WAV/MP3 decoding (ffmpeg fallback for other formats)
- PNG/JPEG output with size control and time slicing
- Palette styles: classic, magma, inferno, viridis, gray
