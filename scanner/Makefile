BINARY := nextassets_scanner
VERSION ?= v0.0.1

# 构建Linux版本
build-linux:
	GOOS=linux GOARCH=amd64 go build -o $(BINARY)-$(VERSION)-linux-amd64 main.go

# 构建macOS版本
build-mac:
	GOOS=darwin GOARCH=arm64 go build -o $(BINARY)-$(VERSION)-macos-arm64 main.go

# 构建Windows版本
build-windows:
	GOOS=windows GOARCH=amd64 go build -o $(BINARY)-$(VERSION)-windows-amd64.exe main.go

# 默认构建当前平台版本
build:
	go build -o $(BINARY) main.go

# 修复数据库
fix-db:
	go run tools/fix_db.go

# 手动执行SQL修复（需要手动连接数据库）
fix-db-sql:
	@echo "请手动执行以下SQL命令："
	@echo "mysql -u <user> -p nextassets < fix_db.sql"

# 清理构建文件
clean:
	rm -f $(BINARY) $(BINARY).exe $(BINARY)-$(VERSION)-*

# 运行程序（需要先构建）
run: build
	./$(BINARY) -h 127.0.0.1

# 安装依赖
deps:
	go mod tidy
	go mod download

.PHONY: build build-linux build-mac build-windows fix-db fix-db-sql clean run deps
