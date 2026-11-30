// Package psi reads the Linux pressure files (PSI).
//
// The kernel writes these files for the whole machine in /proc/pressure,
// and for every cgroup in cpu.pressure, memory.pressure and io.pressure.
// A file looks like this:
//
//	some avg10=0.12 avg60=0.08 avg300=0.02 total=58761459
//	full avg10=0.00 avg60=0.01 avg300=0.00 total=8723454
//
// The some line is the time at least one task was waiting on the
// resource. The full line is the time all tasks were waiting at the same
// time. total is in microseconds and only goes up, so to know the stall
// between two moments we take the difference between two readings.
//
// Parse reads a pressure file from any io.Reader, we use it for one read
// or in tests. FileReader keeps the file open and reads it again in the
// same buffer every round, without allocating memory.
package psi
