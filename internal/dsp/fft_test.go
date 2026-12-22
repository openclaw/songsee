package dsp

import (
	"math/cmplx"
	"testing"
)

func TestFFTImpulse(t *testing.T) {
	x := []complex128{1, 0, 0, 0}
	FFTInPlace(x)
	for i, v := range x {
		if real(v) < 0.99 || real(v) > 1.01 || imag(v) != 0 {
			t.Fatalf("bin %d = %v", i, v)
		}
	}
}

func TestFFTShiftedImpulse(t *testing.T) {
	x := []complex128{0, 1, 0, 0}
	FFTInPlace(x)
	for i, want := range []complex128{1, -1i, -1, 1i} {
		if got := x[i]; cmplx.IsNaN(got) || cmplx.Abs(got-want) > 1e-12 {
			t.Errorf("bin %d = %v, want %v", i, got, want)
		}
	}
}
