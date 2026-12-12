package main

import (
	"bytes"
	"encoding/json"
	"math"
	"testing"
)

const fixture = "../../testdata/bar-reference/synthetic-uniform-bar.json"

func syntheticBar(t *testing.T) prediction {
	t.Helper()

	var out, stderr bytes.Buffer
	if err := run([]string{"-input", fixture}, &out, &stderr); err != nil {
		t.Fatal(err, stderr.String())
	}

	var p prediction
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestSyntheticBar(t *testing.T) {
	p := syntheticBar(t)
	if p.SchemaVersion != 1 || len(p.Modes) != 4 {
		t.Fatalf("unexpected prediction: %+v", p)
	}
	// Analytical free-free roots and independently evaluated scaling.
	wantRoots := []float64{4.7300407449, 7.8532046241, 10.9956078380, 14.1371654913}
	for i, root := range wantRoots {
		g := p.Input
		area := g.WidthM * g.ThicknessM
		secondMoment := g.WidthM * g.ThicknessM * g.ThicknessM * g.ThicknessM / 12
		waveNumber := root / g.LengthM
		wantHz := waveNumber * waveNumber * math.Sqrt(g.YoungPa*secondMoment/(g.Density*area)) / (2 * math.Pi)

		got := p.Modes[i]
		if got.Number != i+1 || math.Abs(got.FrequencyHz-wantHz)/wantHz > 1e-10 {
			t.Fatalf("mode %d: got %+v, want %.9f Hz", i+1, got, wantHz)
		}

		a := got.Participation
		if len(a) != 3 {
			t.Fatalf("mode %d has %d strike values", i+1, len(a))
		}

		if i%2 == 0 && math.Abs(a[0]-a[2]) > 1e-12 {
			t.Fatalf("symmetric bending mode %d: %v", i+1, a)
		}

		if i%2 == 1 && (math.Abs(a[1]) > 1e-12 || math.Abs(a[0]+a[2]) > 1e-12 || math.Abs(a[0]) < 0.1) {
			t.Fatalf("antisymmetric bending mode %d: %v", i+1, a)
		}
	}
}

func TestPhysicalScaling(t *testing.T) {
	p := syntheticBar(t)
	bar := p.Input
	bar.Strikes = []float64{0, 1}
	bar.LengthM *= 2

	result, err := solve(bar, 8)
	if err != nil {
		t.Fatal(err)
	}

	if got := 4 * result.Modes[0].FrequencyHz; math.Abs(got-p.Modes[0].FrequencyHz) > 1e-9 {
		t.Fatalf("frequency did not scale with inverse length squared: %.9f", got)
	}

	for i, m := range result.Modes {
		if i > 0 && m.FrequencyHz <= result.Modes[i-1].FrequencyHz {
			t.Fatalf("frequencies not increasing: %+v", result.Modes)
		}
	}
}

func TestInvalidInput(t *testing.T) {
	for _, args := range [][]string{nil, {"-input", fixture, "-modes", "9"}, {"-input", "does-not-exist.json"}} {
		if err := run(args, &bytes.Buffer{}, &bytes.Buffer{}); err == nil {
			t.Fatalf("run(%v) accepted invalid input", args)
		}
	}

	p := syntheticBar(t)
	for _, strikes := range [][]float64{{0.25, 0.25}, {0, 2}, {0, math.NaN()}} {
		g := p.Input

		g.Strikes = strikes
		if _, err := solve(g, 4); err == nil {
			t.Fatalf("accepted invalid strikes %v", strikes)
		}
	}
}
