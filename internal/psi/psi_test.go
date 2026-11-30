package psi

import (
	"errors"
	"math"
	"os"
	"strings"
	"testing"
)

func TestParseRealCpu(t *testing.T) {
	input := "some avg10=0.02 avg60=0.21 avg300=0.07 total=76985983\n" +
		"full avg10=0.00 avg60=0.00 avg300=0.00 total=0\n"

	reader := strings.NewReader(input)
	got, err := Parse(reader)
	if err != nil {
		t.Fatalf("Parse returned an error %v", err)
	}
	want := Pressure{
		Some:    Line{Avg10: 0.02, Avg60: 0.21, Avg300: 0.07, Total: 76985983},
		Full:    Line{},
		HasSome: true,
		HasFull: true,
	}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseEmptyDataCpu(t *testing.T) {
	input := ""
	_, err := Parse(strings.NewReader(input))
	if !errors.Is(err, ErrMalformed) {
		t.Errorf("got error %v, want ErrMalformed", err)
	}

}

// TestParse implement table driven test to showcase the difference

func TestParse(t *testing.T) {
	t.Parallel() // threadding when running multiple tests
	tests := map[string]struct {
		input        string
		wantPressure Pressure
		wantErr      error
	}{
		`empty data`: {
			input:        "",
			wantPressure: Pressure{},
			wantErr:      ErrMalformed,
		},
		`walid real cpu data`: {
			input: "some avg10=0.02 avg60=0.21 avg300=0.07 total=76985983\n" +
				"full avg10=0.00 avg60=0.00 avg300=0.00 total=0\n",
			wantPressure: Pressure{
				Some:    Line{Avg10: 0.02, Avg60: 0.21, Avg300: 0.07, Total: 76985983},
				Full:    Line{},
				HasSome: true,
				HasFull: true,
			},
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {

			t.Parallel() // threadding for subtests
			// it's not free, go needs to pause the current test
			// register the test in queue, spin up and resume

			reader := strings.NewReader(tt.input)
			got, err := Parse(reader)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("got error %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Parse returned unexpected error: %v", err)
			}

			if got != tt.wantPressure {
				t.Errorf("got %+v \n want %+v", got, tt.wantPressure)
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add("some avg10=1.50 avg60=2.00 avg300=0.50 total=12345\nfull avg10=0.50 avg60=1.00 avg300=0.10 total=5000\n")
	f.Add("some avg10=0.00 avg60=0.00 avg300=0.00 total=0")
	f.Add("")
	f.Add("garbage string = = =")

	f.Fuzz(func(t *testing.T, a string) {
		p, err := Parse(strings.NewReader(a))

		// If the parser reject an input it shall return an error
		// which is totally fine !
		if err != nil {
			return
		}

		if !p.HasFull && !p.HasSome {
			t.Fatal("parsed the input tho input has no line :)")
		}

		if p.Some.Avg10 < 0 || p.Some.Avg300 < 0 || p.Some.Avg60 < 0 {
			t.Fatal("parsed the input tho input contains non-float :)")
		}
		for _, l := range []Line{p.Some, p.Full} {
			for _, v := range []float64{l.Avg10, l.Avg60, l.Avg300} {
				if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 100 {
					t.Fatalf("accepted invalid average %v from input %q", v, a)
				}
			}
		}
	})
}

func BenchmarkParse(b *testing.B) {
	input := "some avg10=0.02 avg60=0.21 avg300=0.07 total=76985983\n" +
		"full avg10=0.00 avg60=0.00 avg300=0.00 total=0\n"
	reader := strings.NewReader(input)

	for b.Loop() {
		reader.Reset(input)
		if _, err := Parse(reader); err != nil {
			b.Fatal(err)
		}
	}
}

var benchInput = []byte("some avg10=1.53 avg60=0.87 avg300=0.21 total=58761459\n" +
	"full avg10=0.00 avg60=0.13 avg300=0.04 total=8723454\n")

func BenchmarkParseBytes(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		if _, err := parseBytes(benchInput); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFileReader(b *testing.B) {
	f, err := os.Open("/proc/pressure/cpu")
	if err != nil {
		b.Skip("no /proc/pressure/cpu on this machine")
	}
	r, err := NewFileReader(f)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = r.Close() }()

	b.ReportAllocs()
	for b.Loop() {
		if _, err := r.ReadPressure(); err != nil {
			b.Fatal(err)
		}
	}
}
