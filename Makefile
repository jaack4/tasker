.PHONY: build install test vet clean

BINARY := tasker
BINDIR ?= $(HOME)/.local/bin

build:
	go build -o $(BINARY) ./cmd/tasker

install:
	mkdir -p $(BINDIR)
	GOBIN=$(BINDIR) go install ./cmd/tasker
	@echo "Installed $(BINARY) to $(BINDIR)/$(BINARY)"

test:
	go test -v ./...

vet:
	go vet ./...

clean:
	rm -f $(BINARY)
