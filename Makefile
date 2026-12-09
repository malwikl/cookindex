.PHONY: authkit-latest build test

# Resolve latest on every build/test; go.mod records Go's resolved dependency.
authkit-latest:
	go get github.com/malwikl/authkit@latest

build: authkit-latest
	go build ./...

test: authkit-latest
	go test ./...
