package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const pairedFixture = "../../testdata/bar-reference/synthetic-paired-strikes.json"

func TestCompareCLI(t *testing.T) {
	var out, stderr bytes.Buffer
	if err := run([]string{"-input", fixture}, &out, &stderr); err != nil {
		t.Fatal(err, stderr.String())
	}

	frozen := filepath.Join(t.TempDir(), "frozen.json")
	if err := os.WriteFile(frozen, out.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	out.Reset()

	if err := run([]string{"compare", "-prediction", frozen, "-observations", pairedFixture}, &out, &stderr); err != nil {
		t.Fatal(err, stderr.String())
	}

	var report comparisonReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatal(err)
	}

	if len(report.PredictionSHA256) != 64 || len(report.CaptureSHA256) != 64 || len(report.Modes) != 2 ||
		report.CalibrationFraction != 0.25 || report.HeldOutFraction != 0.5 {
		t.Fatalf("unexpected report header: %+v", report)
	}

	first, second := report.Modes[0], report.Modes[1]
	if first.PredictionStatus != "finite_contrast" || first.ObservationStatus != "measured_contrast" ||
		first.ObservedContrastRangeDB == nil || first.HeldOut.Detected != 2 || first.Calibration.Detected != 2 {
		t.Fatalf("unexpected measured contrast: %+v", first)
	}

	near(t, first.PredictedContrastDB, 15.7452, 0.001)
	near(t, first.ObservedContrastDB, 16, 1e-10)
	near(t, first.ContrastResidualDB, 0.2548, 0.001)
	near(t, first.HeldOut.MedianFrequencyHz, 1384, 1e-10)

	if math.Abs(first.ObservedContrastRangeDB[0]-15) > 1e-10 ||
		math.Abs(first.ObservedContrastRangeDB[1]-17) > 1e-10 {
		t.Fatalf("unexpected repeatability range: %v", *first.ObservedContrastRangeDB)
	}

	if second.PredictionStatus != "held_out_node" || second.ObservationStatus != "held_out_below_detection" ||
		second.PredictedContrastDB != nil || second.ObservedContrastDB != nil ||
		second.HeldOut.BelowDetection != 2 || second.HeldOut.MedianFrequencyHz != nil {
		t.Fatalf("unexpected node handling: %+v", second)
	}

	near(t, second.ObservedContrastCeilDB, -38, 1e-10)
}

func TestComparisonCensoringAndValidation(t *testing.T) {
	for _, testCase := range []struct {
		name      string
		mutate    func(*pairedCapture)
		wantError string
		status    string
	}{
		{
			name: "partly censored",
			mutate: func(c *pairedCapture) {
				db, hz := -52.0, 3812.0
				c.HeldOut.Takes[0].Peaks[1] = modalPeak{Number: 2, FrequencyHz: &hz, AttackDBFS: &db}
			},
			status: "held_out_partly_below_detection",
		},
		{
			name: "calibration censored",
			mutate: func(c *pairedCapture) {
				ceiling := -65.0
				c.Calibration.Takes[0].Peaks[1] = modalPeak{Number: 2, DetectionCeilDBFS: &ceiling}
			},
			status: "calibration_has_non_detection",
		},
		{
			name: "unknown strike",
			mutate: func(c *pairedCapture) {
				other := 0.45
				c.HeldOut.StrikeFraction = &other
			},
			wantError: "frozen prediction",
		},
		{
			name: "missing impact impulse",
			mutate: func(c *pairedCapture) {
				c.HeldOut.Takes[0].ImpulseNS = nil
			},
			wantError: "positive impulse_ns is required",
		},
		{
			name: "unobserved is not zero",
			mutate: func(c *pairedCapture) {
				c.HeldOut.Takes[0].Peaks[1].DetectionCeilDBFS = nil
			},
			wantError: "use either",
		},
		{
			name: "reused take",
			mutate: func(c *pairedCapture) {
				c.HeldOut.Takes[0].ID = c.Calibration.Takes[0].ID
			},
			wantError: "duplicate take",
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			predicted := syntheticBar(t)

			var observed pairedCapture
			if _, err := readDocument(pairedFixture, &observed); err != nil {
				t.Fatal(err)
			}

			testCase.mutate(&observed)

			report, err := compare(predicted, observed)
			if testCase.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), testCase.wantError) {
					t.Fatalf("got %v, want %q", err, testCase.wantError)
				}

				return
			}

			if err != nil {
				t.Fatal(err)
			}

			m := report.Modes[1]
			if m.ObservationStatus != testCase.status || m.ObservedContrastDB != nil || m.ObservedContrastCeilDB != nil {
				t.Fatalf("unexpected censored mode: %+v", m)
			}
		})
	}
}

func near(t *testing.T, got *float64, want, tolerance float64) {
	t.Helper()

	if got == nil {
		t.Fatalf("got null, want %.9f", want)
	}

	if math.Abs(*got-want) > tolerance {
		t.Fatalf("got %.9f, want %.9f", *got, want)
	}
}
