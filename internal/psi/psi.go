// Package psi parses Linux pressure stall information (PSI) files.
package psi

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"strconv"
)

var (
	newline = []byte{'\n'}
	space   = []byte{' '}
	equals  = []byte{'='}
)

// ErrMalformed is wrapped by every error caused by input that is not a valid pressure file.
var ErrMalformed = errors.New("psi: malformed pressure data")

// kind says which line of a pressure file was parsed
type kind int

const (
	some kind = iota
	full
)

// Line is one line of a pressure file.
type Line struct {
	Avg10, Avg60, Avg300 float64
	Total                uint64
}

// Pressure is a parsed pressure file: its "some" and "full" lines, and which ones were present.
type Pressure struct {
	Some, Full       Line
	HasSome, HasFull bool
}

// parse takes an io.reader, a fileRedaer in this case
// need to construct the fileReader
// FileReader must implement the Read() method
type FileReader struct {
	f   fs.File
	ra  io.ReaderAt // fs.File has no ReadAt method so ra is needed
	buf [256]byte
}

// Takes a file that is already open and turns it into a FileReader
func NewFileReader(f fs.File) (*FileReader, error) {
	ra, ok := f.(io.ReaderAt)
	if !ok {
		return nil, errors.New("psi: file does not support ReadAt")
	}
	return &FileReader{f: f, ra: ra}, nil
}

// Reads an opened file and write it to the buffer up to n until EOF
func (r *FileReader) ReadPressure() (Pressure, error) {
	n, err := r.ra.ReadAt(r.buf[:], 0)
	if err != nil && !errors.Is(err, io.EOF) { // EOF is considered as not-failure
		return Pressure{}, err
	}
	if n == len(r.buf) {
		return Pressure{}, fmt.Errorf("%w: file larger than %d bytes", ErrMalformed, len(r.buf))
	}
	return parseBytes(r.buf[:n])
}

func (r *FileReader) Close() error {
	return r.f.Close()
}

func parseAvg(value []byte) (float64, error) {
	v, err := strconv.ParseFloat(string(value), 64) // temporary: strconv doesn't keep it
	if err != nil {
		return 0, fmt.Errorf("%w: %q is not a number: %v", ErrMalformed, value, err) //nolint:errorlint // hide strconv's error
	}
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("%w: %q is not a finite number", ErrMalformed, value)
	}
	if v < 0 || v > 100 {
		return 0, fmt.Errorf("%w: %q is outside 0 to 100", ErrMalformed, value)
	}
	return v, nil
}

func parseBytes(data []byte) (Pressure, error) {
	var p Pressure
	rest := data

	for len(rest) > 0 {
		var line []byte

		line, rest, _ = bytes.Cut(rest, newline) // rest goes forward by taking the `After`, rest becomes the seconde line

		kind, l, err := parseLine(line)
		if err != nil {
			return Pressure{}, fmt.Errorf("line %q: %w", line, err)
		}
		switch kind {
		case some:
			if p.HasSome {
				return Pressure{}, fmt.Errorf("%w: second \"some\" line", ErrMalformed)
			}
			p.Some, p.HasSome = l, true

		case full:
			if p.HasFull {
				return Pressure{}, fmt.Errorf("%w: second \"full\" line", ErrMalformed)
			}
			p.Full, p.HasFull = l, true
		}
	}
	if !p.HasSome && !p.HasFull {
		return Pressure{}, fmt.Errorf("%w: no pressure lines", ErrMalformed)
	}
	return p, nil
}

func parseLine(line []byte) (kind, Line, error) {
	line = bytes.TrimLeft(line, " ") // if any space before we trim it

	name, rest, _ := bytes.Cut(line, space)
	var kind kind
	switch string(name) {
	case "some":
		kind = some
	case "full":
		kind = full
	case "":
		return 0, Line{}, fmt.Errorf("%w: empty line", ErrMalformed)
	default:
		return 0, Line{}, fmt.Errorf("%w: unknown line %q", ErrMalformed, name)
	}

	var l Line
	var seenAvg10, seenAvg60, seenAvg300, seenTotal bool

	// `rest` gets shorter every time until nothing is left
	// when Cut finds a newline len(rest)>0 becomes false
	for len(rest) > 0 {
		var field []byte
		field, rest, _ = bytes.Cut(rest, space)
		if len(field) == 0 {
			continue
		}
		key, value, found := bytes.Cut(field, equals)
		if !found {
			return 0, Line{}, fmt.Errorf("%w: field %q has no '='", ErrMalformed, field)
		}

		var err error
		switch string(key) {
		case "avg10":
			l.Avg10, err = parseAvg(value)
			seenAvg10 = true
		case "avg60":
			l.Avg60, err = parseAvg(value)
			seenAvg60 = true
		case "avg300":
			l.Avg300, err = parseAvg(value)
			seenAvg300 = true
		case "total":
			l.Total, err = strconv.ParseUint(string(value), 10, 64)
			if err != nil {
				err = fmt.Errorf("%w: %q is not a valid total: %v", ErrMalformed, value, err) //nolint:errorlint // hide strconv's error
			}
			seenTotal = true
		default:
			// unknow keys, inored on purpose
		}
		if err != nil {
			return 0, Line{}, fmt.Errorf("%s: %w", key, err)
		}

	}
	if !seenAvg10 || !seenAvg60 || !seenAvg300 || !seenTotal {
		return 0, Line{}, fmt.Errorf("%w: missing a key in %q", ErrMalformed, line)
	}

	return kind, l, nil
}

// to be removed
// Parse reads all of r and parses it as a pressure file.
func Parse(r io.Reader) (Pressure, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return Pressure{}, fmt.Errorf("reading pressure data: %w", err)
	}
	return parseBytes(data)
}
