BIN_DIR=bin
CMD=./cmd/wololo

.PHONY: build-mac build-windows test lint clean

build-mac:
	CGO_ENABLED=0 go build -trimpath -o $(BIN_DIR)/wololo $(CMD)

build-windows:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o $(BIN_DIR)/wololo.exe $(CMD)

test:
	CGO_ENABLED=0 go test ./...

lint:
	go vet ./...
	GOOS=windows go vet ./...
	golangci-lint run ./...
	GOOS=windows golangci-lint run ./...

clean:
	rm -rf $(BIN_DIR)
