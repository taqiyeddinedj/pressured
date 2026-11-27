// Package main is psitop: a top for cgroup pressure stalls.
package main

import (
	"cmp"
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/cgroup"
)

type config struct {
	Interval time.Duration // int64 but unit is passed by the user
	Top      int
	Root     string
	Once     bool
}

func main() {
	cfg := parseFlags()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := run(ctx, cfg, os.DirFS(cfg.Root), os.Stdout, time.Now)
	if err != nil {
		fmt.Fprintln(os.Stderr, "psitop:", err)
		os.Exit(1)
	}
}

// parseFlags return flags passed via the CLI.
func parseFlags() config {
	var cfg config
	flag.DurationVar(&cfg.Interval, "interval", 2*time.Second, "time between two scans")
	flag.IntVar(&cfg.Top, "top", 10, "cgrups shown per resource")
	flag.StringVar(&cfg.Root, "root", "/sys/fs/cgroup", "cgroup v2 mount point")
	flag.BoolVar(&cfg.Once, "once", false, "print one measurement and exit")

	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "psitop shows which cgroups are stalled on CPU, memory and IO.\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: psitop [flags]\n\nFlags:\n")
		flag.PrintDefaults()
	}

	flag.Parse()

	return cfg
}

// run scans the cgroup tree in fsys every cfg.Interval and prints the most
// stalled cgroups for each resource to out. The first scan only sets a
// baseline, so the first table appears after one interval. Scan errors are
// reported on stderr and do not stop the loop. run returns nil when ctx is
// cancelled or after the first table when cfg.Once is set.
func run(ctx context.Context, cfg config, fsys fs.FS, out io.Writer, now func() time.Time) error {
	var tr cgroup.Tracker

	// Baseline: the first reading only fills the Tracker, so the first
	// round in the loop already has something to compare with.
	samples, err := cgroup.Scan(fsys, now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scan: %v\n", err)
	}
	tr.Update(samples)

	timer := time.NewTimer(cfg.Interval)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			//fmt.Fprintln(out, "\nReceived Signal:", sig)
			return nil

		case <-timer.C:
			samples, err := cgroup.Scan(fsys, now)
			if err != nil {
				fmt.Fprintf(out, "Scan have some failures: %v", err)
			}
			stalls := tr.Update(samples)

			render(out, stalls, cfg.Top)

			if cfg.Once {
				return nil
			}
			timer.Reset(cfg.Interval)
		}

	}
}

// redner prints top `int` per resource (CPU, Memory, IO)
func render(out io.Writer, stalls []cgroup.Stall, top int) {
	var buf strings.Builder

	// we write the clear sequence to clear temrinal first time and after each print
	buf.WriteString("\033[H\033[2J")

	for r := cgroup.CPU; r <= cgroup.IO; r++ {
		fmt.Fprintln(&buf, strings.ToUpper(r.String()))
		for _, s := range topStalls(stalls, r, top) {
			fmt.Fprintf(&buf, "%-60s some %6.2f%%  full %6.2f%%\n", s.Path, s.Some, s.Full)
		}
		// write every resource to our buffer
		fmt.Fprintln(&buf)
	}
	// flush everything to the os.stdout
	fmt.Fprint(out, buf.String())
}

func topStalls(stalls []cgroup.Stall, r cgroup.Resource, top int) []cgroup.Stall {
	var picked []cgroup.Stall

	// we keep only the stall of the chosen resource
	for _, stall := range stalls {
		if stall.Resource == r {
			picked = append(picked, stall)
		}
	}

	// sorting: biggest to lowest; if equal sorted by path
	slices.SortFunc(picked, func(a, b cgroup.Stall) int {
		if c := cmp.Compare(b.Some, a.Some); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})

	if len(picked) > top {
		picked = picked[:top]
	}
	return picked
}
