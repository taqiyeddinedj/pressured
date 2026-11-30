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

// entry is an open pressure file, it contains it's reader, the path to it and the resource it represents
type entry struct {
	reader *psi.FileReader
	dir    string // the cgroup path, what goes into Sample.Path
	res    Resource
}

// Scanner reads every pressure file under fsys. It keeps each file open
// between scans, and walks the tree only every discoverEvery scans.
type Scanner struct {
	fsys          fs.FS
	readers       map[string]entry
	discoverEvery int // used to discover first scan and N scan
	round         int
}

// NewScanner returns a Scanner for the cgroup tree in fsys. It walks the
// tree on its first scan and then once every discoverEvery scans
// (values below 1 mean every scan).
func NewScanner(fsys fs.FS, discoverEvery int) *Scanner {
	if discoverEvery < 1 {
		discoverEvery = 1
	}
	return &Scanner{fsys: fsys, readers: make(map[string]entry), discoverEvery: discoverEvery}
}

// Resource is one of the three resources PSI measures: CPU, memory and IO.
type Resource int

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
			// New pressure file appeared since the last scan, skip to the next sample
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

// Scan reads the pressure files of every cgroup. Every discoverEvery scans,
// including the first, it walks the tree to find cgroups that appeared or
// disappeared, otherwise it only rereads the files already open.
func (s *Scanner) Scan(now func() time.Time) ([]Sample, error) {
	defer func() {
		s.round++
	}()

	if s.round%s.discoverEvery == 0 { // first scan and N scan
		return s.discover(now)
	}

	return s.reread(now)
}

// Discover walks through the given filesystem, using a file-centric logic
// to only target pressure files, and presssure is read using ReadPressure.
// Disocover passes the clock (time function) to readPressure to report each file's time acess.
func (s *Scanner) discover(now func() time.Time) ([]Sample, error) {
	samples := make([]Sample, 0, len(s.readers))
	var errs []error

	// next stores readers used this round
	// next is needed also to close readers not anymore inside the readers (cgroup file are gone)
	next := make(map[string]entry, len(s.readers))

	// We are using the file-centric logic
	// Walkdir must check all scenarios manually to correctly open a file.
	walkErr := fs.WalkDir(s.fsys, ".", func(p string, d fs.DirEntry, err error) error {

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
		// for example: entry captured by callback function is  io.pressure
		// since IO is a constant equal to 2, the loop compares if resource is one of the pressure files
		for r := CPU; r <= IO; r++ {
			if d.Name() != r.File() {
				continue
			}

			reader, err := s.reader(p)
			if err != nil {
				if !gone(err) {
					errs = append(errs, fmt.Errorf("%s: %w", p, err))
				}
				return nil
			}
			pressure, err := reader.ReadPressure()
			at := now()
			if err != nil {
				_ = reader.Close()
				delete(s.readers, p)
				if !gone(err) {
					errs = append(errs, fmt.Errorf("%s: %w", p, err))
				}
				return nil // skip the file
			}

			// at this point pressure is constructed and we can save the reader
			next[p] = entry{reader: reader, dir: path.Dir(p), res: r}
			samples = append(samples, Sample{Path: path.Dir(p), Resource: r, Pressure: pressure, At: at})
			return nil
		}
		return nil // move to the next directory

	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}

	// readers not seen this round are closed,
	// and the rest stay open until the next scan, or until Close
	for p, r := range s.readers {
		if _, seen := next[p]; !seen {
			_ = r.reader.Close()
		}
	}
	s.readers = next

	// Sort by path, then resource, so the result has the same order every time,
	// whatever order the walk or the map gave us.

	slices.SortFunc(samples, func(a, b Sample) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}

		// If both sample have path equal, order based on Resource (CPU, Memory, IO)
		return cmp.Compare(a.Resource, b.Resource)
	})
	return samples, errors.Join(errs...)
}

// reread reads every open pressure file again, without walking the tree.
// Readers whose file has disappeared are closed and forgotten.
func (s *Scanner) reread(now func() time.Time) ([]Sample, error) {
	samples := make([]Sample, 0, len(s.readers))

	var errs []error
	for p, e := range s.readers {
		pressure, err := e.reader.ReadPressure()
		at := now()
		if err != nil {
			_ = e.reader.Close()
			delete(s.readers, p)
			if !gone(err) {
				errs = append(errs, fmt.Errorf("%s: %w", p, err))
			}
			continue
		}
		samples = append(samples, Sample{Path: e.dir, Resource: e.res, Pressure: pressure, At: at})
	}
	slices.SortFunc(samples, func(a, b Sample) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}

		// If both sample have path equal, order based on Resource (CPU, Memory, IO)
		return cmp.Compare(a.Resource, b.Resource)
	})

	return samples, errors.Join(errs...)
}

// reader returns the open reader for p, opening the file the first time it is seen.
func (s *Scanner) reader(p string) (*psi.FileReader, error) {
	// if reader exists already insde the map of readers, return it
	if r, ok := s.readers[p]; ok {
		return r.reader, nil
	}
	file, err := s.fsys.Open(p)
	if err != nil {
		return nil, err
	}
	r, err := psi.NewFileReader(file)
	if err != nil {
		_ = file.Close()
		return nil, err
	}
	return r, nil
}

// Close closes every open reader. Call it when the Scanner is no longer needed.
func (s *Scanner) Close() {
	for _, r := range s.readers {
		_ = r.reader.Close()
	}
	s.readers = nil
}

// gone report whether err means the file or cgroup is no longer exist.
func gone(err error) bool {
	return errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENODEV)
}

// String return the resource's name like "io"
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
