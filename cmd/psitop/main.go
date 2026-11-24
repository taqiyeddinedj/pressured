// Package main is psitop: a top for cgroup pressure stalls.
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/cgroup"
)

func main() {

	// used by the walkCgroup function
	cgroupFS := os.DirFS("/sys/fs/cgroup")
	var tr cgroup.Tracker

	for round := 1; round <= 3; round++ {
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
		time.Sleep(2 * time.Second)
	}

}
