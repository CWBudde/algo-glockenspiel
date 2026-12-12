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
