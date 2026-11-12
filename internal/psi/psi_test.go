package psi

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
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
