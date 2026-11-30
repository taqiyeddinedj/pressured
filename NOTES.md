## run():
It could ve been kept simpler by not taking multiple paramaters, but i 
wanted to learn more about testing but more important to make main much cleaner.


## benchmark:
### before: 
updating Parse, parseLine (parseBytes in between)

```
❯ go tool pprof -alloc_space -list=Parse mem.out
Total: 4.11GB
ROUTINE ======================== github.com/taqiyeddinedj/pressured/internal/psi.BenchmarkParse in /home/taqiyeddine/Projects/pressured/internal/psi/psi_test.go
         0     4.10GB (flat, cum) 99.92% of Total
         .          .    124:func BenchmarkParse(b *testing.B) {
         .          .    125:	input := "some avg10=0.02 avg60=0.21 avg300=0.07 total=76985983\n" +
         .          .    126:		"full avg10=0.00 avg60=0.00 avg300=0.00 total=0\n"
         .          .    127:	reader := strings.NewReader(input)
         .          .    128:
         .          .    129:	for b.Loop() {
         .          .    130:		reader.Reset(input)
         .     4.10GB    131:		Parse(reader)
         .          .    132:	}
         .          .    133:}
ROUTINE ======================== github.com/taqiyeddinedj/pressured/internal/psi.Parse in /home/taqiyeddine/Projects/pressured/internal/psi/psi.go
         0     4.10GB (flat, cum) 99.92% of Total
         .          .     30:func Parse(r io.Reader) (Pressure, error) {
         .          .     31:	scanner := bufio.NewScanner(r)
         .          .     32:	var p Pressure
         .     3.85GB     33:	for scanner.Scan() {
         .   108.51MB     34:		linetext := scanner.Text()
         .   155.51MB     35:		kind, line, err := parseLine(linetext)
         .          .     36:		if err != nil {
         .          .     37:			return Pressure{}, fmt.Errorf("line %q: %w", linetext, err)
         .          .     38:		}
         .          .     39:
         .          .     40:		switch kind {

```

```
❯ go tool pprof -alloc_objects -list=parseLine mem.out
Total: 5182926
ROUTINE ======================== github.com/taqiyeddinedj/pressured/internal/psi.parseLine in /home/taqiyeddine/Projects/pressured/internal/psi/psi.go
         0    2038324 (flat, cum) 39.33% of Total
         .          .     70:func parseLine(line string) (string, Line, error) {
         .    2038324     71:	fields := strings.Fields(line)
         .          .     72:	if len(fields) == 0 {
         .          .     73:		return "", Line{}, fmt.Errorf("%w: empty line", ErrMalformed)
         .          .     74:	}
         .          .     75:	kind := fields[0] // the variable is used for the switch case inside Parser
         .          .     76:

pressured on  main [!?] via 🐹 v1.27.3 
❯ go tool pprof -alloc_space -list=parseLine mem.out
Total: 4.11GB
ROUTINE ======================== github.com/taqiyeddinedj/pressured/internal/psi.parseLine in /home/taqiyeddine/Projects/pressured/internal/psi/psi.go
         0   155.51MB (flat, cum)  3.70% of Total
         .          .     70:func parseLine(line string) (string, Line, error) {
         .   155.51MB     71:	fields := strings.Fields(line)
         .          .     72:	if len(fields) == 0 {
         .          .     73:		return "", Line{}, fmt.Errorf("%w: empty line", ErrMalformed)
         .          .     74:	}
         .          .     75:	kind := fields[0] // the variable is used for the switch case inside Parser
         .          .     76:
```




### after: 

With the new refactoring i made in the Scan function:
scan walks ysing walkdir first time but then uses readers until discoverEvery is reached to walkdir again which reduces five times the allocs/operation
```
pressured on  refactor_scan [!?] via 🐹 v1.27.3 took 6s 
❯ go test -run=^$ -bench=BenchmarkScan ./internal/cgroup/
goos: linux
goarch: amd64
pkg: github.com/taqiyeddinedj/pressured/internal/cgroup
cpu: AMD Ryzen 5 PRO 8540U w/ Radeon 740M Graphics  
BenchmarkScan/walk_every_scan-12         	      78	  15285999 ns/op	       570.0 samples/op	 7227726 B/op	   63696 allocs/op
BenchmarkScan/walk_every_5_scans-12      	     259	   4678466 ns/op	       570.0 samples/op	 1482709 B/op	   12543 allocs/op
BenchmarkScan/reread_only-12             	     676	   1745627 ns/op	       570.0 samples/op	   73728 B/op	       1 allocs/op
PASS
ok  	github.com/taqiyeddinedj/pressured/internal/cgroup	3.744s
```

flame graph for the reread part only:
![flame_graph_reread](benchmark/image.png)