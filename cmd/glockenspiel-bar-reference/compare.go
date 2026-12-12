package main

import (
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"slices"
	"strings"
)

// A paired capture contains independent repeats at two strike positions.
// The modal labels come from the observer, not nearest-frequency matching.
type pairedCapture struct {
	SchemaVersion int     `json:"schema_version"`
	Provenance    string  `json:"provenance"`
	ImpulseMode   string  `json:"impulse_mode"`
	ModeNumbers   []int   `json:"mode_numbers"`
	Calibration   capture `json:"calibration"`
	HeldOut       capture `json:"held_out"`
}

type capture struct {
	StrikeFraction *float64 `json:"strike_fraction"`
	Takes          []take   `json:"takes"`
}

type take struct {
	ID        string      `json:"id"`
	ImpulseNS *float64    `json:"impulse_ns,omitempty"`
	Peaks     []modalPeak `json:"peaks"`
}

type modalPeak struct {
	Number            int      `json:"number"`
	FrequencyHz       *float64 `json:"frequency_hz,omitempty"`
	AttackDBFS        *float64 `json:"attack_dbfs,omitempty"`
	DetectionCeilDBFS *float64 `json:"detection_ceiling_dbfs,omitempty"`
}

type comparisonReport struct {
	SchemaVersion       int           `json:"schema_version"`
	Model               string        `json:"model"`
	PredictionSHA256    string        `json:"prediction_sha256"`
	CaptureSHA256       string        `json:"capture_sha256"`
	CaptureProvenance   string        `json:"capture_provenance"`
	ImpulseMode         string        `json:"impulse_mode"`
	CalibrationFraction float64       `json:"calibration_strike_fraction"`
	HeldOutFraction     float64       `json:"held_out_strike_fraction"`
	Modes               []modeCompare `json:"modes"`
}

type summaries struct {
	Detected          int      `json:"detected"`
	BelowDetection    int      `json:"below_detection"`
	MedianFrequencyHz *float64 `json:"detected_median_frequency_hz"`
	MedianErrorCents  *float64 `json:"detected_median_frequency_error_cents"`
}

type modeCompare struct {
	Number                  int         `json:"number"`
	PredictedFrequencyHz    float64     `json:"predicted_frequency_hz"`
	PredictionStatus        string      `json:"prediction_status"`
	ObservationStatus       string      `json:"observation_status"`
	Calibration             summaries   `json:"calibration"`
	HeldOut                 summaries   `json:"held_out"`
	PredictedContrastDB     *float64    `json:"predicted_contrast_db"`
	ObservedContrastDB      *float64    `json:"observed_contrast_db"`
	ObservedContrastRangeDB *[2]float64 `json:"observed_contrast_range_db"`
	ObservedContrastCeilDB  *float64    `json:"observed_contrast_ceiling_db"`
	ContrastResidualDB      *float64    `json:"observed_minus_predicted_contrast_db"`
}

func runCompare(args []string, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("glockenspiel-bar-reference compare", flag.ContinueOnError)
	flags.SetOutput(stderr)
	predPath := flags.String("prediction", "", "previously frozen prediction JSON")

	obsPath := flags.String("observations", "", "paired repeated-strike observations JSON")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}

	if *predPath == "" || *obsPath == "" || flags.NArg() != 0 {
		return errors.New("usage: glockenspiel-bar-reference compare -prediction PREDICTION.json -observations CAPTURE.json")
	}

	var predicted prediction

	predictionBytes, err := readDocument(*predPath, &predicted)
	if err != nil {
		return err
	}

	var observed pairedCapture

	observationBytes, err := readDocument(*obsPath, &observed)
	if err != nil {
		return err
	}

	result, err := compare(predicted, observed)
	if err != nil {
		return err
	}

	result.PredictionSHA256 = fmt.Sprintf("%x", sha256.Sum256(predictionBytes))
	result.CaptureSHA256 = fmt.Sprintf("%x", sha256.Sum256(observationBytes))

	return writeDocument(out, result)
}

func compare(predicted prediction, observed pairedCapture) (comparisonReport, error) {
	switch {
	case predicted.SchemaVersion != 1 || predicted.Input.SchemaVersion != 1 || predicted.Model != uniformBeamModel:
		return comparisonReport{}, errors.New("expected a schema-1 uniform bar prediction")
	case observed.SchemaVersion != 1 || strings.TrimSpace(observed.Provenance) == "":
		return comparisonReport{}, errors.New("capture schema_version 1 and provenance are required")
	case observed.ImpulseMode != "equal" && observed.ImpulseMode != "measured":
		return comparisonReport{}, errors.New("impulse_mode must be equal or measured")
	case len(observed.ModeNumbers) == 0:
		return comparisonReport{}, errors.New("at least one mode number is required")
	}

	before := observed.Calibration.StrikeFraction

	after := observed.HeldOut.StrikeFraction
	if before == nil || after == nil || *before == *after {
		return comparisonReport{}, errors.New("distinct calibration and held-out strike fractions are required")
	}

	fractions := predicted.Input.Strikes
	firstIdx := slices.Index(fractions, *before)

	secondIdx := slices.Index(fractions, *after)
	if firstIdx < 0 || secondIdx < 0 {
		return comparisonReport{}, errors.New("both capture fractions must be present in the frozen prediction")
	}

	bar := predicted.Input

	massRoot := math.Sqrt(bar.Density * bar.LengthM * bar.WidthM * bar.ThicknessM)
	if !positiveFinite(massRoot) {
		return comparisonReport{}, errors.New("prediction bar mass must be positive and finite")
	}

	predictedModes := make(map[int]mode, len(predicted.Modes))
	for _, m := range predicted.Modes {
		if _, exists := predictedModes[m.Number]; exists || m.Number < 1 || !positiveFinite(m.FrequencyHz) ||
			len(m.Participation) != len(fractions) || !finite(m.Participation[firstIdx]) || !finite(m.Participation[secondIdx]) {
			return comparisonReport{}, fmt.Errorf("invalid predicted mode %d", m.Number)
		}

		predictedModes[m.Number] = m
	}

	requested := make(map[int]bool, len(observed.ModeNumbers))
	for _, number := range observed.ModeNumbers {
		if _, found := predictedModes[number]; !found || requested[number] {
			return comparisonReport{}, fmt.Errorf("unavailable or duplicate requested mode %d", number)
		}

		requested[number] = true
	}

	allTakeIDs := make(map[string]bool)

	base, err := collect(observed.Calibration, requested, observed.ImpulseMode, allTakeIDs)
	if err != nil {
		return comparisonReport{}, fmt.Errorf("calibration: %w", err)
	}

	held, err := collect(observed.HeldOut, requested, observed.ImpulseMode, allTakeIDs)
	if err != nil {
		return comparisonReport{}, fmt.Errorf("held-out: %w", err)
	}

	report := comparisonReport{
		SchemaVersion: 1, Model: predicted.Model, CaptureProvenance: observed.Provenance,
		ImpulseMode: observed.ImpulseMode, CalibrationFraction: *before, HeldOutFraction: *after,
		Modes: make([]modeCompare, 0, len(observed.ModeNumbers)),
	}
	for _, number := range observed.ModeNumbers {
		m := predictedModes[number]
		result := compareMode(m, firstIdx, secondIdx, massRoot, base[number], held[number])
		report.Modes = append(report.Modes, result)
	}

	return report, nil
}

func finite(x float64) bool {
	return !math.IsNaN(x) && !math.IsInf(x, 0)
}
