BINARY := nextassets_scanner
VERSION ?= v0.0.1

build-linux:
	GOOS=linux GOARCH=amd64 go build -o $(BINARY)-$(VERSION)-linux-amd64 main.go

build-mac:
	GOOS=darwin GOARCH=arm64 go build -o $(BINARY)-$(VERSION)-macos-arm64 main.go

build-windows:
	GOOS=windows GOARCH=amd64 go build -o $(BINARY)-$(VERSION)-windows-amd64.exe main.go

build:
	go build -o $(BINARY) main.go

fix-db:
	go run tools/fix_db.go

fix-db-sql:
	@echo "Run the following SQL manually:"
	@echo "mysql -u <user> -p nextassets < fix_db.sql"

clean:
	rm -f $(BINARY) $(BINARY).exe $(BINARY)-$(VERSION)-*

run: build
	./$(BINARY) -h 127.0.0.1

deps:
	go mod tidy
	go mod download

.PHONY: build build-linux build-mac build-windows fix-db fix-db-sql clean run deps
