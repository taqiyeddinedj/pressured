// Package main is psitop: a top for cgroup pressure stalls.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/cgroup"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// TODO:
	// Add flags, change printing
	run(ctx, 2*time.Microsecond)
}

func run(ctx context.Context, interval time.Duration) {
	timer := time.NewTimer(interval)
	defer timer.Stop()

	// used by the walkCgroup function
	cgroupFS := os.DirFS("/sys/fs/cgroup")
	var tr cgroup.Tracker
	var round int

	for {
		select {
		case sig := <-ctx.Done():
			fmt.Println("\nReceived Signal:", sig)
			return

		case <-timer.C:
			samples, err := cgroup.Scan(cgroupFS, time.Now)
			if err != nil {
				fmt.Printf("Scan have some failures: %v", err)
			}

			stalls := tr.Update(samples)
			fmt.Printf("round %d: %d samples, %d stalls\n", round, len(samples), len(stalls))

			for _, s := range stalls {
				if s.Some > 0 {
					fmt.Printf("%-60s %-7v some %6.2f%% (%v)  full %6.2f%% (%v)  over %v\n",
						s.Path, s.Resource, s.Some, s.SomeStalled, s.Full, s.FullStalled, s.Interval)
				}
			}
			round++

			timer.Reset(2 * time.Second)
		}

	}
}
