package cgroup

import (
	"testing"
	"testing/fstest"
	"time"
)

const okFile = "some avg10=0.00 avg60=0.00 avg300=0.00 total=100\n" +
	"full avg10=0.00 avg60=0.00 avg300=0.00 total=50\n"

func TestScan(t *testing.T) {
	mockFS := fstest.MapFS{
		"a.service/cpu.pressure":    {Data: []byte(okFile)},
		"a.service/memory.pressure": {Data: []byte(okFile)},
		"a.service/io.pressure":     {Data: []byte(okFile)},
		"empty.slice/cgroup.procs":  {Data: []byte("123\n")},
	}
	fixed := time.Date(2026, 11, 20, 14, 58, 22, 20, time.UTC)
	// never knew we need to mock time
	fakeNow := func() time.Time { return fixed }

	samples, err := Scan(mockFS, fakeNow)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	if len(samples) != 3 {
		t.Fatalf("got %d samples, want 3", len(samples))
	}

	for i, want := range []Resource{CPU, Memory, IO} {
		if samples[i].Resource != want || samples[i].Path != "a.service" {
			t.Errorf("sample %d = %s %v, want a.service %v", i, samples[i].Path, samples[i].Resource, want)
		}
	}
}
