package main

import (
	"fmt"
	//	"log"
	"os"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/cgroup"
	//"github.com/taqiyeddinedj/pressured/internal/psi"
)

func main() {

	// used by the walkCgroup function
	cgroupFS := os.DirFS("/sys/fs/cgroup")
	samples, err := cgroup.Scan(cgroupFS, time.Now)
	if err != nil {
		fmt.Printf("Scan have some failures: %v", err)
	}

	fmt.Println("samples:", len(samples))
	for _, s := range samples {
		fmt.Printf("%-60s %-7v some total=%d\n", s.Path, s.Resource, s.Pressure.Some.Total)
	}
}
