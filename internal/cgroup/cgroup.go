// Package cgroup walks the cgroup v2 tree, reads pressure files and turns readings into stalls.
package cgroup

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"

	"path"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/psi"
)

// Resource is one of the three resources PSI measures: CPU, memory and IO.
type Resource int

func (r Resource) String() string {
	switch r {
	case CPU:
		return "cpu"
	case Memory:
		return "memory"
	case IO:
		return "io"
	default:
		return fmt.Sprintf("Resource(%d)", r)
	}
}

// Thre three resources used for pressure lookup
const (
	CPU Resource = iota
	Memory
	IO
)

// Sample stores path to the visited resource file, Pressure and the moment it was captured.
type Sample struct {
	Path     string
	Resource Resource
	Pressure psi.Pressure
	At       time.Time
}

// Stall is the representation of how much one cgroup stalled on one resource during one interval.
// some and full hold a percentage of calculated total during an interval
// Interval is calculated at runtime somewhere else by subtracting (to - from)
type Stall struct {
	Path                     string
	Resource                 Resource
	Some, Full               float64
	Interval                 time.Duration
	SomeStalled, FullStalled time.Duration
}

// Tracker is used in a way we can read all pressure file, wait 2 secondes and then read again
// remembers the last sample of each cgroup and resource, and turns consecutive scans into stalls
type Tracker struct {
	last map[key]Sample
}

type key struct {
	path string
	res  Resource
}

func (s Sample) key() key {
	return key{
		path: s.Path,
		res:  s.Resource,
	}
}

/*
func NewTracker(n int) *Tracker{
	return &Tracker{
		prev: make(map[key]Sample),
	}
}
*/

// StallPercent is the math behind percentages. it takes the two total values of last two scan
// per cgroup file and return the percentage over the intervall
func StallPercent(prev, curr uint64, from, to time.Time) (float64, error) {
	if curr < prev {
		return 0, fmt.Errorf("stall counter decreased: prev (%d) > curr (%d)", prev, curr)
	}
	elapsed := to.Sub(from)
	if elapsed <= 0 {
		return 0, fmt.Errorf("invald time range: `to` (%s) must be after `from` (%s), got delta %v", to, from, elapsed)
	}
	delta := float64(curr - prev)
	percentage := (delta / (float64(elapsed) / float64(time.Microsecond))) * 100

	if percentage > 100 {
		percentage = 100
	}
	return percentage, nil
}

// Update stores the new samples and return the stalls for each cgroup
func (t *Tracker) Update(samples []Sample) []Stall {
	// Important note: last is newer than prev.

	if t.last == nil {
		t.last = make(map[key]Sample, len(samples))

		// filling the tracker with initial samples
		// only on first Scan()
		for _, sample := range samples {
			k := sample.key()
			t.last[k] = sample
		}
		return []Stall{}
	}
	// Tracker is now filled on first run by all the scanned samples (cgroup pressures)

	// looping through new samples means we can get new not-yet-stored samples in tracker
	// tracker can also hold disappeared samples (cgroup pressure file is deleted)
	// that's why tracker must be updated after each scan
	next := make(map[key]Sample, len(samples))
	out := make([]Stall, 0, len(samples))

	for _, sample := range samples {
		k := sample.key()
		next[k] = sample // we keep active samples for next scan

		// Look up the previous sample for k (ok is false if this cgroup/resource appeared after the last scan).
		prev, ok := t.last[k]

		// Save the current sample as the new baseline for the next scan (overwriting the old one, or inserting a new key).
		// this left here intentionally, because its wrong, and it will keep old cgroup samples as zombies
		// instead we have a temp tracker called next that pass all new samples to our tracker
		// t.last[k] = sample

		if !ok {
			// New pressure file appeared since the last scan
			continue
		}

		interval := sample.At.Sub(prev.At)

		percentageFull, err := StallPercent(prev.Pressure.Full.Total, sample.Pressure.Full.Total, prev.At, sample.At)
		if err != nil {
			continue
		}
		percentageSome, err := StallPercent(prev.Pressure.Some.Total, sample.Pressure.Some.Total, prev.At, sample.At)
		if err != nil {
			continue
		}

		someStalled := time.Duration(sample.Pressure.Some.Total-prev.Pressure.Some.Total) * time.Microsecond
		fullStalled := time.Duration(sample.Pressure.Full.Total-prev.Pressure.Full.Total) * time.Microsecond

		out = append(out, Stall{
			Path:        sample.Path,
			Resource:    sample.Resource,
			Some:        percentageSome,
			Full:        percentageFull,
			SomeStalled: someStalled,
			FullStalled: fullStalled,
			Interval:    interval,
		})

	}
	t.last = next
	return out
}

// Scan walks through the given filesystem, using a file-centric logic
// to only target pressure files, and presssure is read using readPressure.
// Scan passes the clock (time function) to readPressure to report each file's time acess.
func Scan(fsys fs.FS, now func() time.Time) ([]Sample, error) {
	var samples []Sample
	var errs []error

	// We are using the file-centric logic
	// Walkdir must check all scenarios manually to correctly open a file.
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {

		if err != nil {
			if !gone(err) {
				errs = append(errs, fmt.Errorf("%s: %w", p, err))
			}
			return nil // we keep walking traversing the treeeeeee
		}

		if d.IsDir() {
			return nil
		}

		// After this if condition, p (filename path) is guaranteed to be a file.

		// the for loop filters files (cpu.procs, cgroups.threads...) and only reads pressure files
		//
		// the for loop runs two times in worst case
		// for example: entry captured by callback function is  io.pressure
		// since IO is a constant equal to 2, the loop compares if resource is one of the pressure files
		for r := CPU; r <= IO; r++ {
			if d.Name() != r.File() {
				continue
			}

			pressure, at, err := readPressure(fsys, p, now)
			if err != nil {
				if !gone(err) {
					errs = append(errs, fmt.Errorf("%s: %w", p, err))
				}
				return nil
			}
			samples = append(samples, Sample{Path: path.Dir(p), Resource: r, Pressure: pressure, At: at})

			return nil
		}

		return nil

	})
	if err != nil {
		errs = append(errs, err)
	}

	// Sort collected samples even if WalkDir stopped early on an error,
	// so after Scan being called we still receive partial results alongside errors.Join(errs...).

	// the order of scan samples is not needed at all (only one test depends on it)
	// i will remove it later on, lefted her for benchmark test later on.
	slices.SortFunc(samples, func(a, b Sample) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}

		// If both sample have path equal, order based on Resource (CPU, Memory, IO)
		return cmp.Compare(a.Resource, b.Resource)
	})
	return samples, errors.Join(errs...)
}

// readPressure
func readPressure(fsys fs.FS, name string, now func() time.Time) (psi.Pressure, time.Time, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return psi.Pressure{}, time.Time{}, err
	}
	defer func() { _ = f.Close() }()

	pressure, err := psi.Parse(f)
	at := now()
	return pressure, at, err
}

// File is used to rerun resources names
func (r Resource) File() string {
	switch r {
	case CPU:
		return "cpu.pressure"
	case Memory:
		return "memory.pressure"
	case IO:
		return "io.pressure"
	default:
		return ""
	}
}

// gone report whether err means the file or cgroup is no longer exist.
func gone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENODEV)
}
