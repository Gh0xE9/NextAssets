BINARY := nextassets_scanner
VERSION ?= v0.0.1

# build for Linux
build-linux:
	GOOS=linux GOARCH=amd64 go build -o $(BINARY)-$(VERSION)-linux-amd64 main.go

# build for macOS
build-mac:
	GOOS=darwin GOARCH=arm64 go build -o $(BINARY)-$(VERSION)-macos-arm64 main.go

# build for Windows
build-windows:
	GOOS=windows GOARCH=amd64 go build -o $(BINARY)-$(VERSION)-windows-amd64.exe main.go

# build for the current platform
build:
	go build -o $(BINARY) main.go

# repair the database
fix-db:
	go run tools/fix_db.go

# manual SQL repair (connect to the database yourself)
fix-db-sql:
	@echo "Run the following SQL manually:"
	@echo "mysql -u <user> -p nextassets < fix_db.sql"

# clean build output
clean:
	rm -f $(BINARY) $(BINARY).exe $(BINARY)-$(VERSION)-*

# run (build first)
run: build
	./$(BINARY) -h 127.0.0.1

# install dependencies
deps:
	go mod tidy
	go mod download

.PHONY: build build-linux build-mac build-windows fix-db fix-db-sql clean run deps
