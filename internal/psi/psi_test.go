package psi

import (
	"errors"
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
				if !errors.Is(tt.wantErr, ErrMalformed) {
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
