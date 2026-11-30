// Package main is stalltop: a top for cgroup pressure stalls.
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
	"regexp"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/cgroup"
	"golang.org/x/term"
)

type config struct {
	Interval      time.Duration // time between two scans, like 2s or 500ms
	Top           int           // how many cgroups to show per resource
	Root          string        // the cgroup v2 tree to scan
	Once          bool          // measure one interval, print, and exit
	DiscoverEvery int           // walk the cgroup tree once every DiscoverEvery
}

// Patterns used by shortPath to shorten long IDs in cgroup paths
var (
	// containerID matches the 64-character hex IDs of Docker and containerd containers.
	containerID = regexp.MustCompile(`[0-9a-f]{64}`)
	// podUID matches a pod UID in a cgroup name: the usual form with underscores,
	// or the 32 characters of a static pod.
	podUID = regexp.MustCompile(`[0-9a-f]{8}(_[0-9a-f]{4}){3}_[0-9a-f]{12}|[0-9a-f]{32}`)
)

func main() {
	cfg := parseFlags()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	err := run(ctx, cfg, os.DirFS(cfg.Root), os.Stdout, time.Now)
	if err != nil {
		stop() // so defer stop() can run when shutting the program
		fmt.Fprintln(os.Stderr, "stalltop:", err)
		os.Exit(1)
	}
}

// parseFlags returns the settings read from the command-line flags.
func parseFlags() config {
	var cfg config
	flag.DurationVar(&cfg.Interval, "interval", 2*time.Second, "time between two scans")
	flag.IntVar(&cfg.Top, "top", 10, "cgroups shown per resource")
	flag.StringVar(&cfg.Root, "root", "/sys/fs/cgroup", "cgroup v2 mount point")
	flag.BoolVar(&cfg.Once, "once", false, "print one measurement and exit")
	flag.IntVar(&cfg.DiscoverEvery, "discover-every", 5, "walk the cgroup tree once every this many scans")

	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "stalltop shows which cgroups are stalled on CPU, memory and IO.\n\n")
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: stalltop [flags]\n\nFlags:\n")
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
	if cfg.Top < 1 {
		return fmt.Errorf("-top must be at least 1, got %d", cfg.Top)
	}
	if cfg.Interval <= 0 {
		return fmt.Errorf("-interval must be positive, got %v", cfg.Interval)
	}
	var tr cgroup.Tracker
	scanner := cgroup.NewScanner(fsys, cfg.DiscoverEvery)
	defer scanner.Close()

	// Baseline: the first reading only fills the Tracker, so the first
	// round in the loop already has something to compare with.
	samples, err := scanner.Scan(now)
	if err != nil {
		fmt.Fprintf(os.Stderr, "scan: %v\n", err)
	}
	tr.Update(samples)

	if !cfg.Once {
		fmt.Fprint(out, "\033[?1049h\033[?7l")       // alternate screen on, line wrapping off
		defer fmt.Fprint(out, "\033[?7h\033[?1049l") // line wrapping back on, alternate screen off
	}
	timer := time.NewTimer(cfg.Interval)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil

		case <-timer.C:
			samples, err := scanner.Scan(now)
			if err != nil {
				fmt.Fprintf(os.Stderr, "Scan have some failures: %v\n", err)
			}
			stalls := tr.Update(samples)
			// render but do not clear if cfg.Once == true
			render(out, stalls, cfg.Top, !cfg.Once)
			if cfg.Once {
				return nil
			}
			timer.Reset(cfg.Interval)
		}
	}
}

// render prints the top stalled cgroups for each resource (CPU, memory, IO) to out.
// If clearScreen is true, it clears the terminal first.
func render(out io.Writer, stalls []cgroup.Stall, top int, clearScreen bool) {
	var buf strings.Builder
	if clearScreen {
		// fit the three sections in the window, keeping the last line free
		if _, rows := terminalSize(out); rows > 0 {
			top = max(1, min(top, (rows-10)/3))
		}
		buf.WriteString("\033[H\033[2J") // move the cursor to the top and clear the screen
	}

	tw := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	for r := cgroup.CPU; r <= cgroup.IO; r++ {
		fmt.Fprintln(tw, strings.ToUpper(r.String()))
		fmt.Fprintln(tw, "SOME\tFULL\tCGROUP")
		for _, s := range topStalls(stalls, r, top) {
			fmt.Fprintf(tw, "%6.2f%%\t%6.2f%%\t%s\n", s.Some, s.Full, shortPath(s.Path))
		}
		fmt.Fprintln(tw)
	}

	tw.Flush() // compute the widths and write the aligned table into buf
	// one write, so the terminal gets the whole table at once (no flicker)
	fmt.Fprint(out, buf.String())
}

// topStalls returns the top most stalled cgroups for resource r,
// sorted from most to least stalled, ties broken by path.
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

// shortPath shortens the IDs in a cgroup path for display: container IDs keep
// their first 12 characters and pod UIDs their first 8.
func shortPath(p string) string {
	p = containerID.ReplaceAllStringFunc(p, func(id string) string { return id[:12] })
	p = podUID.ReplaceAllStringFunc(p, func(id string) string { return id[:8] })
	return p
}

// terminalSize returns the width and height of the terminal out writes to,
// or 0, 0 if out is not a terminal.
func terminalSize(out io.Writer) (cols, rows int) {
	f, ok := out.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		return 0, 0
	}
	cols, rows, err := term.GetSize(int(f.Fd()))
	if err != nil {
		return 0, 0
	}
	return cols, rows
}
