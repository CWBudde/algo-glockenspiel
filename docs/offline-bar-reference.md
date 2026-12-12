# Offline bar reference: uniform bending baseline

Run the separate CLI, which does not feed the shipped synth or web build:

```sh
go run ./cmd/glockenspiel-bar-reference -input testdata/bar-reference/synthetic-uniform-bar.json -modes 4
```

The version-1 JSON uses SI units. Strike fractions are distances from the same
end divided by total length. When adapting the input to a real uniform bar,
record the instrument/bar identity, measurement protocol, and material source
in `provenance`. Document support, mallet and measurement uncertainty
separately. Do not silently use uniform dimensions for an undercut bar.

This is Euler–Bernoulli weak-axis bending of a uniform rectangular bar, not
FEM. With length L, thickness h, modulus E and density ρ, mode n has cyclic
frequency zₙ² h √(E / (12ρ)) / (2πL²), where the positive elastic roots satisfy
cos(zₙ) cosh(zₙ) = 1. The two rigid-body modes are omitted. For the synthetic
input, the first three frequencies are approximately 1384, 3814 and 7477 Hz.
The higher modes of a short or thick bar particularly warrant checking against
a shear-aware beam model or 3D elasticity.

`point_force_participation_per_sqrt_kg` is the signed mode shape at the strike
position, normalized to unit modal mass. For an identical point force, it
gives relative mode excitation for that mode across strike locations. The
sign is a mode-shape convention; these values are not microphone amplitudes
or preset gains. For example, the center of the ideal bar does not excite the
second bending mode, whose shape is antisymmetric. There is no damping,
torsion, contact simulation, support loading, or radiation in this slice.

The fixture is synthetic. The recorded packs lack paired, position-labeled
strikes and corresponding measured bar geometry, so they cannot validate
absolute predictions here. Next: measure one actual bar and two strike
positions; reserve one strike for validation, and compare the baseline against
mesh-converged elastic modes before considering any synth preset change.

## Frozen paired-strike comparison

Predict from the measured bar dimensions and both strike positions **before**
inspecting the held-out recordings. Store the resulting prediction unchanged.
The following example demonstrates the protocol on synthetic numbers only:

```sh
go run ./cmd/glockenspiel-bar-reference \
  -input testdata/bar-reference/synthetic-uniform-bar.json > prediction.json
go run ./cmd/glockenspiel-bar-reference compare -prediction prediction.json \
  -observations testdata/bar-reference/synthetic-paired-strikes.json > comparison.json
```

Record at least two strikes per position with the same bar, mallet, support,
microphone position/gain, and processing window. Label the same physical mode
in every take; the comparison does not match by nearest frequency, which
would hide wrong assignments close to a predicted frequency. Measure the
impact impulse in N·s if possible and use `"impulse_mode": "measured"`;
`"equal"` assumes the impulses are comparable and takes no impulse values.
Neither option compensates for changed contact duration or force spectrum.
Keep the mode-selection and detection rules fixed before checking the
held-out position.

The existing `glockenspiel analyze --keep-level --json --window 1s --reference
TAKE.wav` can help label peaks. Use a common measurement window and map
`frequency_hz` and the onset fit's `attack_db` to a mode's `frequency_hz` and
`attack_dbfs`. Do not use relative `level_db` or independently normalized
takes. Check the fit and reject clipped or uncertain takes rather than
treating the peak picker as ground truth. If a target is below detection,
enter a separately estimated **upper limit** as `detection_ceiling_dbfs`;
an omitted peak or the absence of a detection threshold is not a zero.
Each selected mode needs exactly one observation or upper limit per take.

The report includes the SHA-256 of both input files, detected median
frequencies and cents errors, the held-out minus calibration dB contrast, and
its range over observed repeat extremes (not a confidence interval).
Measured-impulse mode first subtracts `20 log10(impulse_ns)` from each level.
For one and the same mode, taking a contrast cancels the unknown constant
microphone transfer factor under the fixed setup assumptions. Absolute gain,
damping, and modes not represented by the beam remain outside the test.
A predicted node yields a status rather than a made-up finite dB value.
A wholly censored held-out group with fully observed calibration yields
only an upper limit; partly censored data never gets a point contrast.
The command makes no pass/fail decision about sound quality or validation.
