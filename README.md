# SSH Tunnel GUI

跨平台SSH端口转发GUI工具，支持Windows和macOS。

## 下载

从 [Releases](../../releases) 页面下载预编译版本，或通过GitHub Actions的Artifacts获取最新构建。

## 功能

- ✅ SSH命令一键解析
- ✅ 本地端口转发 (-L)
- ✅ 远程端口转发 (-R)
- ✅ 密码认证
- ✅ 代理命令快速复制

## 项目结构

```
├── main.go                 # Windows版 (walk GUI)
├── go.mod
├── macos/                  # macOS版 (Fyne GUI)
│   ├── main.go
│   ├── go.mod
│   └── build.sh
└── .github/workflows/      # CI/CD自动构建
    └── build-macos.yml
```

## 本地构建

### Windows

```powershell
go build -ldflags="-H windowsgui" -o ssh_tunnel.exe .
```

### macOS

```bash
cd macos
./build.sh
```

## 自动构建 (CI/CD)

本项目使用GitHub Actions自动构建：

1. 推送代码到GitHub仓库
2. 访问 **Actions** 标签页
3. 点击最新的工作流运行
4. 在 **Artifacts** 下载构建产物

产物包含：
- `ssh-tunnel-macos`: macOS .app包和DMG安装镜像
- `ssh-tunnel-windows`: Windows exe可执行文件

## License

MIT
