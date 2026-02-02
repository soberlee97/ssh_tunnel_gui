# SSH Tunnel GUI - macOS Build Makefile

APP_NAME = SSHTunnel
BINARY_NAME = ssh_tunnel
MODULE = ssh_tunnel_gui_macos

.PHONY: all deps build build-app clean run

all: build

# 下载依赖
deps:
	go mod tidy
	go mod download

# 编译二进制
build: deps
	CGO_ENABLED=1 go build -o $(BINARY_NAME) .

# 编译macOS .app包
build-app: deps
	fyne package -os darwin -name $(APP_NAME)

# 交叉编译 (从其他平台编译macOS版本需要特殊配置)
build-darwin:
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -o $(BINARY_NAME)_darwin_amd64 .

build-darwin-arm64:
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -o $(BINARY_NAME)_darwin_arm64 .

# 清理
clean:
	rm -f $(BINARY_NAME)
	rm -f $(BINARY_NAME)_darwin_*
	rm -rf $(APP_NAME).app

# 运行
run: build
	./$(BINARY_NAME)
