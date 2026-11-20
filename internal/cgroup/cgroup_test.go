package cgroup

import (
	"errors"
	"io/fs"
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

	samples, err := Scan(mockFS, fakeNow)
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

			samples, err := Scan(fsys, fakeNow)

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
