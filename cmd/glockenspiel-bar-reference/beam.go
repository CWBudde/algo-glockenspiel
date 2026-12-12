package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

const uniformBeamModel = "uniform-rectangular-free-free-euler-bernoulli-bending"

// solve is the weak-axis Euler–Bernoulli model of a uniform rectangular bar
// with perfectly free ends. Translation and rotation are rigid-body modes
// and are not included. Neither loss nor radiation is modeled.
func solve(bar geometry, count int) (prediction, error) {
	if bar.SchemaVersion != 1 {
		return prediction{}, errors.New("geometry schema_version must be 1")
	}

	if strings.TrimSpace(bar.Provenance) == "" {
		return prediction{}, errors.New("geometry provenance is required")
	}

	if count < 1 || count > 8 {
		return prediction{}, errors.New("modes must be between 1 and 8")
	}

	for _, v := range []struct {
		name  string
		value float64
	}{
		{"length_m", bar.LengthM},
		{"width_m", bar.WidthM},
		{"thickness_m", bar.ThicknessM},
		{"density_kg_m3", bar.Density},
		{"young_pa", bar.YoungPa},
	} {
		if !positiveFinite(v.value) {
			return prediction{}, fmt.Errorf("%s must be positive and finite", v.name)
		}
	}

	if bar.ThicknessM > bar.WidthM {
		return prediction{}, errors.New("thickness_m must not exceed width_m for weak-axis bending")
	}

	if len(bar.Strikes) < 2 {
		return prediction{}, errors.New("at least two distinct strike fractions are required")
	}

	distinct := false

	for _, x := range bar.Strikes {
		if !(x >= 0 && x <= 1) {
			return prediction{}, errors.New("strike fractions must lie between 0 and 1 from the same end")
		}

		distinct = distinct || x != bar.Strikes[0]
	}

	if !distinct {
		return prediction{}, errors.New("at least two distinct strike fractions are required")
	}

	mass := bar.Density * bar.LengthM * bar.WidthM * bar.ThicknessM
	// I/A = thickness²/12 for a rectangular section. Factoring it out
	// avoids separately raising small measurements to the third power.
	hzScale := (bar.ThicknessM / bar.LengthM) / bar.LengthM * math.Sqrt(bar.YoungPa/bar.Density/12) / (2 * math.Pi)
	if !positiveFinite(mass) || !positiveFinite(hzScale) {
		return prediction{}, errors.New("geometry is outside the numeric range")
	}

	result := prediction{1, uniformBeamModel, bar, make([]mode, 0, count)}
	for n := 1; n <= count; n++ {
		root := bendingRoot(n)
		frequency := root * root * hzScale
		// Integrate on the dimensionless coordinate 0..1. 512 even
		// intervals resolve the highest spatial frequency supported here.
		const steps = 512

		var sum float64

		for i := 0; i <= steps; i++ {
			phi := bendingShape(root, n, float64(i)/steps)
			weight := 2

			switch {
			case i == 0 || i == steps:
				weight = 1
			case i%2 == 1:
				weight = 4
			}

			sum += float64(weight) * phi * phi
		}

		norm := math.Sqrt(mass * (sum / (3 * steps)))
		if !positiveFinite(frequency) || !positiveFinite(norm) {
			return prediction{}, errors.New("mode is outside the numeric range")
		}

		m := mode{Number: n, FrequencyHz: frequency, Participation: make([]float64, len(bar.Strikes))}
		for i, x := range bar.Strikes {
			m.Participation[i] = bendingShape(root, n, x) / norm
		}

		result.Modes = append(result.Modes, m)
	}

	return result, nil
}

func positiveFinite(x float64) bool {
	return x > 0 && !math.IsInf(x, 0)
}

// The positive bending roots obey cos(z) cosh(z) = 1. Dividing by
// cosh(z) keeps the residual bounded. The root at zero is not elastic.
func bendingRoot(n int) float64 {
	center := (float64(n) + 0.5) * math.Pi
	lo, hi := center-math.Pi/4, center+math.Pi/4
	residual := func(z float64) float64 { return math.Cos(z) - 1/math.Cosh(z) }

	sign := math.Signbit(residual(lo))
	for range 56 {
		mid := (lo + hi) / 2
		if math.Signbit(residual(mid)) == sign {
			lo = mid
		} else {
			hi = mid
		}
	}

	return (lo + hi) / 2
}

// Using the center as origin keeps the symmetric and antisymmetric
// solutions bounded. Equal contributions at the end enforce zero moment;
// the eigenvalue equation also enforces zero end shear.
func bendingShape(z float64, n int, x float64) float64 {
	k := z * (x - 0.5)
	if n%2 == 1 {
		return math.Cosh(k)/math.Cosh(z/2) + math.Cos(k)/math.Cos(z/2)
	}

	return math.Sinh(k)/math.Sinh(z/2) + math.Sin(k)/math.Sin(z/2)
}
