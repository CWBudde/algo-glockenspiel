package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// Levels have had their independently measured per-take impulse removed,
// when available. They are never normalized to this or another peak.
type modalSamples struct {
	levels      []float64
	frequencies []float64
	ceilings    []float64
}

func collect(series capture, requested map[int]bool, impulseMode string, seenIDs map[string]bool) (map[int]*modalSamples, error) {
	if len(series.Takes) < 2 {
		return nil, errors.New("need at least two takes per position")
	}

	result := make(map[int]*modalSamples, len(requested))
	for number := range requested {
		result[number] = &modalSamples{}
	}

	for _, strike := range series.Takes {
		if strings.TrimSpace(strike.ID) == "" || seenIDs[strike.ID] {
			return nil, fmt.Errorf("empty or duplicate take ID %q", strike.ID)
		}

		seenIDs[strike.ID] = true

		adjustment, err := impulseAdjustment(strike.ImpulseNS, impulseMode)
		if err != nil {
			return nil, fmt.Errorf("take %s: %w", strike.ID, err)
		}

		if len(strike.Peaks) != len(requested) {
			return nil, fmt.Errorf("take %s must have one observation per requested mode", strike.ID)
		}

		seen := make(map[int]bool, len(requested))

		for _, peak := range strike.Peaks {
			samples, exists := result[peak.Number]
			if !exists || seen[peak.Number] {
				return nil, fmt.Errorf("take %s contains unexpected or repeated mode %d", strike.ID, peak.Number)
			}

			seen[peak.Number] = true

			if err := samples.add(peak, adjustment); err != nil {
				return nil, fmt.Errorf("take %s mode %d: %w", strike.ID, peak.Number, err)
			}
		}
	}

	return result, nil
}

func impulseAdjustment(impulse *float64, kind string) (float64, error) {
	if kind == "equal" {
		if impulse != nil {
			return 0, errors.New("impulse_ns is not used in equal mode")
		}

		return 0, nil
	}

	if impulse == nil || !positiveFinite(*impulse) {
		return 0, errors.New("a positive impulse_ns is required in measured mode")
	}

	return 20 * math.Log10(*impulse), nil
}

func (s *modalSamples) add(peak modalPeak, adjustment float64) error {
	validDB := func(p *float64) bool { return p != nil && *p >= -1000 && *p <= 1000 }
	switch {
	case peak.FrequencyHz != nil && positiveFinite(*peak.FrequencyHz) &&
		validDB(peak.AttackDBFS) && peak.DetectionCeilDBFS == nil:
		s.frequencies = append(s.frequencies, *peak.FrequencyHz)
		s.levels = append(s.levels, *peak.AttackDBFS-adjustment)
	case peak.FrequencyHz == nil && peak.AttackDBFS == nil && validDB(peak.DetectionCeilDBFS):
		s.ceilings = append(s.ceilings, *peak.DetectionCeilDBFS-adjustment)
	default:
		return errors.New("use either positive frequency_hz and attack_dbfs, or only detection_ceiling_dbfs")
	}

	return nil
}

func compareMode(m mode, firstIdx, secondIdx int, massRoot float64, base, held *modalSamples) modeCompare {
	result := modeCompare{
		Number: m.Number, PredictedFrequencyHz: m.FrequencyHz,
		Calibration: summarize(base, m.FrequencyHz), HeldOut: summarize(held, m.FrequencyHz),
	}

	first := math.Abs(m.Participation[firstIdx])
	second := math.Abs(m.Participation[secondIdx])
	// In the normalized, dimensionless shape this is below useful
	// physical precision but above numerical residue at ideal nodes.
	const normalizedNodeThreshold = 1e-10
	switch {
	case first*massRoot < normalizedNodeThreshold:
		result.PredictionStatus = "calibration_node"
	case second*massRoot < normalizedNodeThreshold:
		result.PredictionStatus = "held_out_node"
	default:
		result.PredictionStatus = "finite_contrast"
		db := 20 * (math.Log10(second) - math.Log10(first))
		result.PredictedContrastDB = &db
	}

	switch {
	case len(base.ceilings) > 0:
		result.ObservationStatus = "calibration_has_non_detection"
	case len(held.levels) == 0:
		result.ObservationStatus = "held_out_below_detection"
		upper := slices.Max(held.ceilings) - slices.Min(base.levels)
		result.ObservedContrastCeilDB = &upper
	case len(held.ceilings) > 0:
		result.ObservationStatus = "held_out_partly_below_detection"
	default:
		result.ObservationStatus = "measured_contrast"
		observed := median(held.levels) - median(base.levels)
		result.ObservedContrastDB = &observed
		result.ObservedContrastRangeDB = &[2]float64{
			slices.Min(held.levels) - slices.Max(base.levels),
			slices.Max(held.levels) - slices.Min(base.levels),
		}

		if result.PredictedContrastDB != nil {
			residual := observed - *result.PredictedContrastDB
			result.ContrastResidualDB = &residual
		}
	}

	return result
}

func summarize(samples *modalSamples, predictedHz float64) summaries {
	result := summaries{Detected: len(samples.levels), BelowDetection: len(samples.ceilings)}
	if len(samples.frequencies) > 0 {
		frequency := median(samples.frequencies)
		cents := 1200 * (math.Log2(frequency) - math.Log2(predictedHz))
		result.MedianFrequencyHz = &frequency
		result.MedianErrorCents = &cents
	}

	return result
}

func median(values []float64) float64 {
	copied := slices.Clone(values)
	slices.Sort(copied)

	half := len(copied) / 2
	if len(copied)%2 == 0 {
		return copied[half-1]/2 + copied[half]/2
	}

	return copied[half]
}
