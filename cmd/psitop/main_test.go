package main

import (
	"slices"
	"testing"
	"time"

	"github.com/taqiyeddinedj/pressured/internal/cgroup"
)

func TestTopStalls(t *testing.T) {

	tests := map[string]struct {
		r      cgroup.Resource
		top    int
		want   []cgroup.Stall
		stalls []cgroup.Stall
	}{
		`Unknow resource, returns empty`: {
			r: cgroup.Resource(99), // (CPU, Memory, IO) == (0, 1, 2)
			stalls: []cgroup.Stall{{
				Path:     "/sys/fs/cgroup/cpu.pressure",
				Resource: cgroup.CPU,
				Some:     0.41,
				Full:     0.00,
				Interval: 2 * time.Microsecond,
			},
			},
			want: nil,
		},
		`filters, sort descending, breaks ties by path, and limits to top`: {
			r:   cgroup.CPU,
			top: 2,
			stalls: []cgroup.Stall{
				{Path: "/b", Resource: cgroup.CPU, Some: 0.50},
				{Path: "/a", Resource: cgroup.CPU, Some: 0.50},
				{Path: "/c", Resource: cgroup.CPU, Some: 0.90},
				{Path: "/memory", Resource: cgroup.Memory, Some: 0.99}, // SHOULD BE SKIPPED
			},
			want: []cgroup.Stall{
				{Path: "/c", Resource: cgroup.CPU, Some: 0.90},
				{Path: "/a", Resource: cgroup.CPU, Some: 0.50},
			},
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := TopStalls(tt.stalls, tt.r, tt.top)

			if !slices.Equal(got, tt.want) {
				t.Errorf("TopStalls() = %+v, want %+v", got, tt.want)
			}
		})
	}

}
