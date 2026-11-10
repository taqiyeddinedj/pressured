.PHONY: tets lint bench fuzz cover clean

test:
	go test -race ./...

lint:
	golangci-lint run 

# skip all normal test and only run benchmarks
bench:
	go test -run '^$$' -bench . -benchmem ./internal/...

fuzz:
	go test -run '^$$' -fuzz FuzzParse -fuzztime 60s ./internal/psi

cover:
	go test -cover ./...


# psitop is a real file, rebuilt only when a .go file is newer than it. 
psitop: $(wildcard cmd/psitop/*.go internal/*/*.go)
	go build -o psitop ./cmd/psitop

clean:
	rm -f psitop *.out

greet:
	@echo "hello $$HOME"

	