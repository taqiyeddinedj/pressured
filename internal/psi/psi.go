package psi

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

func concat(values []string) string {
	sb := strings.Builder{}
	for _, value := range values {
		_, _ = sb.WriteString(value)
	}
	return sb.String()
}

type Line struct {
	Avg10, Avg60, Avg300 float64
	Total                uint64
}

type Pressure struct {
	Some, Full       Line
	HasSome, HasFull bool
}

var ErrMalformed = errors.New("psi: malformed pressure data")

// Parse:
// Reads a pressure file and returns its "some" and "full" lines
func Parse(r io.Reader) (Pressure, error) {
	scanner := bufio.NewScanner(r)
	var p Pressure
	for scanner.Scan() {
		linetext := scanner.Text()
		kind, line, err := parseLine(linetext)
		if err != nil {
			return Pressure{}, fmt.Errorf("line %q: %w", linetext, err)
		}

		switch kind {
		case "some":
			// to avoid the value getting replaced in case a file has two 'some' entries
			// kernel generates them properly, but the code reads them from an io.Reader
			//
			if p.HasSome {
				return Pressure{}, fmt.Errorf("%w: second \"some\" line", ErrMalformed)
			}
			p.Some = line
			p.HasSome = true
		case "full":
			// same thing for Full entry
			if p.HasFull {
				return Pressure{}, fmt.Errorf("%w: second \"full\" line", ErrMalformed)
			}
			p.Full = line
			p.HasFull = true
		default:
			return Pressure{}, fmt.Errorf("%w: unknown line %q", ErrMalformed, kind)
		}
	}
	if err := scanner.Err(); err != nil {
		return Pressure{}, fmt.Errorf("%w: scanner failed", err)
	}
	if !p.HasSome && !p.HasFull {
		return Pressure{}, fmt.Errorf("%w: no pressure lines", ErrMalformed)
	}
	return p, nil
}

func parseLine(line string) (string, Line, error) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", Line{}, fmt.Errorf("%w: empty line", ErrMalformed)
	}
	kind := fields[0] // the variable is used for the switch case inside Parser

	var l Line
	var err error
	var seenAvg10, seenAvg60, seenAvg300, seenTotal bool

	for _, field := range fields[1:] { // Skipping the first field 'some' or 'full'
		key, value, found := strings.Cut(field, "=")
		if !found {
			return "", Line{}, fmt.Errorf("%w: field %q has no '='", ErrMalformed, field)
		}

		switch key {
		case "avg10":
			l.Avg10, err = parseAvg(value)
			if err != nil {
				return "", Line{}, fmt.Errorf("%w: avg10 %q: %v", ErrMalformed, value, err)
			}
			seenAvg10 = true

		case "avg60":
			l.Avg60, err = parseAvg(value)
			if err != nil {
				return "", Line{}, fmt.Errorf("%w: avg60 %q: %v", ErrMalformed, value, err)
			}
			seenAvg60 = true

		case "avg300":
			l.Avg300, err = parseAvg(value)
			if err != nil {
				return "", Line{}, fmt.Errorf("%w: avg300 %q: %v", ErrMalformed, value, err)
			}
			seenAvg300 = true

		case "total":
			l.Total, err = strconv.ParseUint(value, 10, 64)
			if err != nil {
				return "", Line{}, fmt.Errorf("%w: total %q: %v", ErrMalformed, value, err)
			}
			seenTotal = true

		default:
			// unknown keys :), ignored on purpose.

		}

	}
	if !seenAvg10 || !seenAvg60 || !seenAvg300 || !seenTotal {
		return "", Line{}, fmt.Errorf("%w: missing a key in %q", ErrMalformed, line)
	}
	return kind, l, nil
}

func parseAvg(value string) (float64, error) {
	v, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a number: %v", ErrMalformed, value, err)
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%w: %q is not a finite number", ErrMalformed, value)
	}
	if v < 0 || v > 100 {
		return 0, fmt.Errorf("%w: %q is outside 0 to 100", ErrMalformed, value)
	}
	return v, nil
}

// StallPercent takes the total value of last two scan
// per cgroup file and return the percentage over the intervall
func StallPercent() {

}
