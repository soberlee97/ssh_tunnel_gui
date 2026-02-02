#!/bin/bash
# SSH Tunnel GUI - macOS 构建脚本
# 在macOS上运行此脚本进行构建

set -e

echo "🔧 SSH Tunnel GUI - macOS 构建"
echo "================================"

# 检查Go版本
if ! command -v go &> /dev/null; then
    echo "❌ 错误: 未找到Go，请先安装 Go 1.21+"
    echo "   下载地址: https://go.dev/dl/"
    exit 1
fi

GO_VERSION=$(go version | grep -oE 'go[0-9]+\.[0-9]+' | head -1)
echo "✓ Go版本: $GO_VERSION"

# 下载依赖
echo ""
echo "📦 下载依赖..."
go mod tidy
go mod download

# 构建二进制
echo ""
echo "🔨 构建应用..."
CGO_ENABLED=1 go build -o ssh_tunnel .

# 检查是否安装了fyne工具
if command -v fyne &> /dev/null; then
    echo ""
    echo "📱 打包为 macOS .app..."
    fyne package -os darwin -name SSHTunnel
    echo "✓ 已生成 SSHTunnel.app"
else
    echo ""
    echo "💡 提示: 如需生成 .app 包，请安装 fyne 工具:"
    echo "   go install fyne.io/fyne/v2/cmd/fyne@latest"
fi

echo ""
echo "✅ 构建完成!"
echo "   运行命令: ./ssh_tunnel"
