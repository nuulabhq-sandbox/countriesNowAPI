.PHONY: test check build

test:
	go test -race ./...

check: test
	go vet ./...
	test -z "$$(gofmt -l *.go)"

build:
	CGO_ENABLED=0 go build -trimpath -o countries .
