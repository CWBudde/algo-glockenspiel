// Command glockenspiel-bar-reference predicts and compares bending modes for an ideal bar.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
)

type geometry struct {
	SchemaVersion int       `json:"schema_version"`
	Provenance    string    `json:"provenance"`
	LengthM       float64   `json:"length_m"`
	WidthM        float64   `json:"width_m"`
	ThicknessM    float64   `json:"thickness_m"`
	Density       float64   `json:"density_kg_m3"`
	YoungPa       float64   `json:"young_pa"`
	Strikes       []float64 `json:"strike_fractions"`
}

type mode struct {
	Number        int       `json:"number"`
	FrequencyHz   float64   `json:"frequency_hz"`
	Participation []float64 `json:"point_force_participation_per_sqrt_kg"`
}

type prediction struct {
	SchemaVersion int      `json:"schema_version"`
	Model         string   `json:"model"`
	Input         geometry `json:"input"`
	Modes         []mode   `json:"modes"`
}

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, out, stderr io.Writer) error {
	if len(args) > 0 && args[0] == "compare" {
		return runCompare(args[1:], out, stderr)
	}

	flags := flag.NewFlagSet("glockenspiel-bar-reference", flag.ContinueOnError)
	flags.SetOutput(stderr)
	input := flags.String("input", "", "path to geometry JSON")

	count := flags.Int("modes", 4, "number of elastic bending modes (1–8)")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}

		return err
	}

	if *input == "" || flags.NArg() != 0 {
		return errors.New("usage: glockenspiel-bar-reference -input BAR.json [-modes N]")
	}

	var bar geometry
	if _, err := readDocument(*input, &bar); err != nil {
		return err
	}

	result, err := solve(bar, *count)
	if err != nil {
		return err
	}

	return writeDocument(out, result)
}

func readDocument(path string, target any) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}

	var extra json.RawMessage
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s must contain exactly one JSON document", path)
	}

	return data, nil
}

func writeDocument(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")

	return encoder.Encode(value)
}
