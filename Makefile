BIN_DIR := bin

.PHONY: all build test test-race vet clean

all: vet test build

build:
	@mkdir -p $(BIN_DIR)
	go build -o $(BIN_DIR)/fagadb ./cmd/fagadb
	go build -o $(BIN_DIR)/faga-cli ./cmd/faga-cli

test:
	go test -v ./...

test-race:
	go test -race -v ./...

vet:
	go vet ./...

clean:
	rm -rf $(BIN_DIR)
