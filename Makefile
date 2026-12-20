.PHONY: build test vet run
build:
	go build -trimpath -ldflags="-s -w" -o nocoderest-lite ./cmd/nocoderest-lite
test:
	go test ./...
vet:
	go vet ./...
run: build
	./nocoderest-lite -config config.example.json
