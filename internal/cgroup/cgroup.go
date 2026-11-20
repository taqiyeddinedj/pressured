package cgroup

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"

	//"os"
	"path"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/psi"
)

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

const (
	CPU Resource = iota
	Memory
	IO
)

type Sample struct {
	Path     string
	Resource Resource
	Pressure psi.Pressure
	At       time.Time
}

func Scan(fsys fs.FS, now func() time.Time) ([]Sample, error) {
	var samples []Sample
	var errs []error

	// Walkdir must check all scenarios manually to correctly open a file.
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {

		if err != nil {
			if !gone(err) {
				errs = append(errs, fmt.Errorf("%s: %w", p, err))
			}
			return nil // we keep walking traversing the treeeeeee
		}

		// We are using the file-centric logic
		if d.IsDir() {
			return nil
		}

		// p is guaranteed to be a file here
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

	slices.SortFunc(samples, func(a, b Sample) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}

		// If both sample have path equal, order based on Resource (CPU, Memory, IO)
		return cmp.Compare(a.Resource, b.Resource)
	})
	return samples, errors.Join(errs...)
}

func readPressure(fsys fs.FS, name string, now func() time.Time) (psi.Pressure, time.Time, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return psi.Pressure{}, time.Time{}, err
	}
	defer f.Close()

	pressure, err := psi.Parse(f)
	at := now()
	return pressure, at, err
}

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
