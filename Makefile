.PHONY: build install test vet clean

BINARY := tasker

build:
	go build -o $(BINARY) ./cmd/tasker

install:
	go install ./cmd/tasker

test:
	go test -v ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
