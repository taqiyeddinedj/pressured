package main

import (
	"fmt"
	"log"
	"os"

	"github.com/taqiyeddinedj/pressured/internal/psi"
)

func main() {
	filepath := "/sys/fs/cgroup/cpu.pressure"
	file, err := os.Open(filepath)
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()
	p, err := psi.Parse(file)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%+v\n", p)
}
