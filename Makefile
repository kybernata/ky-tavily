.PHONY: build check test race
build:
	CGO_ENABLED=0 go build -trimpath -o bin/ky-tavily ./cmd/ky-tavily
test:
	go test -timeout 30s ./...
race:
	go test -race -timeout 30s ./...
check: test
	go vet ./...
	test -z "$$(gofmt -l assets cmd internal)"
