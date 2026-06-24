BIN := bbqr-paperark

.PHONY: build test vet fmt clean install

build:
	go build -o $(BIN) ./cmd/bbqr-paperark

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

clean:
	rm -f $(BIN)

install:
	go install ./cmd/bbqr-paperark
