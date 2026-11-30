package cgroup

import (
	"errors"
	"io/fs"
	"math"
	"os"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/psi"
)

const okFile = "some avg10=0.00 avg60=0.00 avg300=0.00 total=100\n" +
	"full avg10=0.00 avg60=0.00 avg300=0.00 total=50\n"

const badFile = "1dsfbbijsdkjdsq\nsdqdsqd$$"

func TestScan(t *testing.T) {

	mockFS := fstest.MapFS{
		"a.service/cpu.pressure":    {Data: []byte(okFile)},
		"a.service/memory.pressure": {Data: []byte(okFile)},
		"a.service/io.pressure":     {Data: []byte(okFile)},
		"b.service/cpu.pressure":    {Data: []byte(badFile)},
		"b.service/memory.pressure": {Data: []byte(badFile)},
		"b.service/io.pressure":     {Data: []byte(badFile)},
		"empty.slice/cgroup.procs":  {Data: []byte("123\n")},
		"empty.service":             {Mode: fs.ModeDir},
	}

	fixed := time.Date(2026, 11, 20, 14, 58, 22, 20, time.UTC)
	// never knew we need to mock time
	fakeNow := func() time.Time { return fixed }
	scanner := NewScanner(mockFS, 5)
	samples, err := scanner.Scan(fakeNow)
	if err == nil {
		t.Fatal("expected an error for b.service, got nil")
	}

	if !errors.Is(err, psi.ErrMalformed) {
		t.Errorf("error should wrap psi.ErrMalFormed, got: %v", err)
	}

	// simply we are checking:
	// 1. directories get skipped
	// 2. bad files are skipped also, so only good samples returned<
	if len(samples) != 3 {
		t.Fatalf("got %d samples, want 3", len(samples))
	}

	for i, want := range []Resource{CPU, Memory, IO} {
		if samples[i].Resource != want || samples[i].Path != "a.service" {
			t.Errorf("sample %d = %s %v, want a.service %v", i, samples[i].Path, samples[i].Resource, want)
		}
	}
}

// need to represent a gone file system
type goneFS struct {
	fs.FS
	gone string // is the path nem for the gone file
	err  error
}

// our goneFS implement the Open in a way any file it opens
// is considered as gone with err PathError
func (g goneFS) Open(name string) (fs.File, error) {
	if name == g.gone {
		return nil, &fs.PathError{Op: "open", Path: name, Err: g.err}
	}
	return g.FS.Open(name)
}

func TestScanGoneFiles(t *testing.T) {
	clean := fstest.MapFS{
		"a.service/cpu.pressure":    {Data: []byte(okFile)},
		"a.service/memory.pressure": {Data: []byte(okFile)},
		"a.service/io.pressure":     {Data: []byte(okFile)},
	}
	fixed := time.Date(2026, 11, 20, 14, 58, 22, 20, time.UTC)
	// never knew we need to mock time
	fakeNow := func() time.Time { return fixed }

	tests := map[string]struct {
		err     error
		wantErr bool
	}{
		"removed before it was opened": {err: fs.ErrNotExist, wantErr: false},
		"removed after it was opened":  {err: syscall.ENODEV, wantErr: false},
		"a real problme, not a gone":   {err: fs.ErrPermission, wantErr: true},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			fsys := goneFS{FS: clean, gone: "a.service/io.pressure", err: tt.err}
			scanner := NewScanner(fsys, 5)
			samples, err := scanner.Scan(fakeNow)

			// gone() reports an error related to permission
			// error not received and expected one is a failed test
			if tt.wantErr && err == nil {
				t.Fatal("expected an error, got nil")
			}

			// test 1 and 2 are covered by this condition
			// gone() skips first two Errors,
			// any other error is appded and returned by Scan()
			if !tt.wantErr && err != nil {
				t.Fatalf("a vanished file must be skipped quietly, got: %v", err)
			}
			if len(samples) != 2 {
				t.Fatalf("got %d samples, want 2 (cpu and memory)", len(samples))
			}
			for _, s := range samples {
				if s.Resource == IO {
					t.Error("got an io sample for the file that failed")
				}
			}
		})
	}

}

func TestStallPercent(t *testing.T) {
	from := time.Date(2026, 11, 20, 14, 58, 20, 0, time.UTC)

	tests := map[string]struct {
		prev, curr uint64        // totals, in microseconds
		elapsed    time.Duration // time between the two readings
		want       float64       // expected percentage
		wantErr    bool
	}{
		"half the time stalled":   {prev: 0, curr: 1_000_000, elapsed: 2 * time.Second, want: 50},
		"no stall":                {prev: 500, curr: 500, elapsed: 2 * time.Second, want: 0},
		"interval longer than 2s": {prev: 0, curr: 2_070_000, elapsed: 2070 * time.Millisecond, want: 100},
		"rounding above 100":      {prev: 0, curr: 2_000_100, elapsed: 2 * time.Second, want: 100},
		"counter went backwards":  {prev: 1000, curr: 999, elapsed: 2 * time.Second, wantErr: true},
		"no time passed":          {prev: 0, curr: 100, elapsed: 0, wantErr: true},
		"less than a microsecond": {prev: 0, curr: 0, elapsed: 500 * time.Nanosecond, want: 0},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got, err := StallPercent(tt.prev, tt.curr, from, from.Add(tt.elapsed))

			if tt.wantErr && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr {
				return
			}
			if math.Abs(got-tt.want) > 1e-9 {
				t.Errorf("got %f%%, want %f%%", got, tt.want)
			}
			t.Logf("Math is mathing: wanted %f, got: %f\n", tt.want, got)
		})
	}
}

func BenchmarkScan(b *testing.B) {
	fsys := os.DirFS("/sys/fs/cgroup")

	bench := func(b *testing.B, discoverEvery int) {
		s := NewScanner(fsys, discoverEvery)
		defer s.Close()
		_, _ = s.Scan(time.Now) // warm-up: the first scan always walks and opens every reader
		var n int
		b.ReportAllocs()
		for b.Loop() {
			samples, _ := s.Scan(time.Now)
			n = len(samples)
		}
		b.ReportMetric(float64(n), "samples/op")
	}

	b.Run("walk every scan", func(b *testing.B) { bench(b, 1) })
	b.Run("walk every 5 scans", func(b *testing.B) { bench(b, 5) })
	b.Run("reread only", func(b *testing.B) { bench(b, math.MaxInt) })
}
