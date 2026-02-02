package main

import (
	"fmt"
	"io"
	"net"
	"regexp"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"golang.org/x/crypto/ssh"
)

// SSHInfo 存储解析后的SSH连接信息
type SSHInfo struct {
	Port   string
	Domain string
	User   string
}

// Tunnel SSH隧道管理
type Tunnel struct {
	client   *ssh.Client
	listener net.Listener
	running  bool
	mu       sync.Mutex
}

var tunnel = &Tunnel{}

// parseSSHCommand 解析SSH命令
func parseSSHCommand(cmd string) (*SSHInfo, error) {
	info := &SSHInfo{User: "root"}

	portRegex := regexp.MustCompile(`-p\s+(\d+)`)
	if match := portRegex.FindStringSubmatch(cmd); len(match) > 1 {
		info.Port = match[1]
	}

	userHostRegex := regexp.MustCompile(`(\w+)@([\w.-]+)`)
	if match := userHostRegex.FindStringSubmatch(cmd); len(match) > 2 {
		info.User = match[1]
		info.Domain = match[2]
	}

	if info.Port == "" || info.Domain == "" {
		return nil, fmt.Errorf("无法解析SSH命令")
	}
	return info, nil
}

// StartLocalForward 启动本地端口转发 (-L)
func (t *Tunnel) StartLocalForward(sshAddr, user, password, localPort, remotePort string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.running {
		return fmt.Errorf("隧道已在运行")
	}

	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	client, err := ssh.Dial("tcp", sshAddr, config)
	if err != nil {
		return fmt.Errorf("SSH连接失败: %v", err)
	}
	t.client = client

	listener, err := net.Listen("tcp", "127.0.0.1:"+localPort)
	if err != nil {
		client.Close()
		return fmt.Errorf("监听本地端口失败: %v", err)
	}
	t.listener = listener
	t.running = true

	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				if t.running {
					continue
				}
				return
			}

			go func(localConn net.Conn) {
				defer localConn.Close()

				remoteConn, err := client.Dial("tcp", "127.0.0.1:"+remotePort)
				if err != nil {
					return
				}
				defer remoteConn.Close()

				go io.Copy(remoteConn, localConn)
				io.Copy(localConn, remoteConn)
			}(conn)
		}
	}()

	return nil
}

// StartRemoteForward 启动远程端口转发 (-R)
func (t *Tunnel) StartRemoteForward(sshAddr, user, password, localPort, remotePort string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.running {
		return fmt.Errorf("隧道已在运行")
	}

	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	client, err := ssh.Dial("tcp", sshAddr, config)
	if err != nil {
		return fmt.Errorf("SSH连接失败: %v", err)
	}
	t.client = client

	listener, err := client.Listen("tcp", "0.0.0.0:"+remotePort)
	if err != nil {
		client.Close()
		return fmt.Errorf("远程监听失败: %v", err)
	}
	t.listener = listener
	t.running = true

	go func() {
		for {
			remoteConn, err := listener.Accept()
			if err != nil {
				if t.running {
					continue
				}
				return
			}

			go func(remote net.Conn) {
				defer remote.Close()

				localConn, err := net.Dial("tcp", "127.0.0.1:"+localPort)
				if err != nil {
					return
				}
				defer localConn.Close()

				go io.Copy(localConn, remote)
				io.Copy(remote, localConn)
			}(remoteConn)
		}
	}()

	return nil
}

// Stop 停止隧道
func (t *Tunnel) Stop() {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.running = false
	if t.listener != nil {
		t.listener.Close()
		t.listener = nil
	}
	if t.client != nil {
		t.client.Close()
		t.client = nil
	}
}

// IsRunning 检查隧道状态
func (t *Tunnel) IsRunning() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.running
}

func main() {
	myApp := app.New()
	myApp.Settings().SetTheme(theme.DarkTheme())
	myWindow := myApp.NewWindow("SSH 端口转发工具")
	myWindow.Resize(fyne.NewSize(500, 550))

	// 输入控件
	sshCmdEntry := widget.NewEntry()
	sshCmdEntry.SetPlaceHolder("如: ssh -p 49670 root@xxx.aigate.cc")

	passwordEntry := widget.NewPasswordEntry()
	passwordEntry.SetPlaceHolder("输入SSH密码")

	localPortEntry := widget.NewEntry()
	localPortEntry.SetText("26666")

	remotePortEntry := widget.NewEntry()
	remotePortEntry.SetText("26666")

	// 状态标签
	statusLabel := widget.NewLabel("状态: 未连接")
	statusLabel.Importance = widget.LowImportance

	// 转发路径预览
	previewLabel := widget.NewLabel("转发路径: --")

	// 代理提示
	proxyHintEntry := widget.NewMultiLineEntry()
	proxyHintEntry.SetText("export http_proxy=http://127.0.0.1:26666\nexport https_proxy=http://127.0.0.1:26666")
	proxyHintEntry.Wrapping = fyne.TextWrapWord
	proxyHintEntry.Disable()

	// 转发模式
	isLocalMode := true
	localModeBtn := widget.NewButton("本地转发 (-L): 远程 → 本地", nil)
	remoteModeBtn := widget.NewButton("远程转发 (-R): 本地 → 远程", nil)
	localModeBtn.Importance = widget.HighImportance

	// 更新预览
	updatePreview := func() {
		info, err := parseSSHCommand(sshCmdEntry.Text)
		if err != nil {
			previewLabel.SetText("转发路径: 请输入有效的SSH命令")
			return
		}

		local := localPortEntry.Text
		remote := remotePortEntry.Text
		var cmd string

		if isLocalMode {
			cmd = fmt.Sprintf("本地 %s -> SSH -> 远程 %s (%s)", local, remote, info.Domain)
		} else {
			cmd = fmt.Sprintf("远程 %s -> SSH -> 本地 %s (%s)", remote, local, info.Domain)
		}
		previewLabel.SetText("转发路径: " + cmd)

		proxyHintEntry.SetText(fmt.Sprintf("export http_proxy=http://127.0.0.1:%s\nexport https_proxy=http://127.0.0.1:%s", remote, remote))
	}

	// 模式切换事件
	localModeBtn.OnTapped = func() {
		isLocalMode = true
		localModeBtn.Importance = widget.HighImportance
		remoteModeBtn.Importance = widget.MediumImportance
		localModeBtn.Refresh()
		remoteModeBtn.Refresh()
		updatePreview()
	}

	remoteModeBtn.OnTapped = func() {
		isLocalMode = false
		remoteModeBtn.Importance = widget.HighImportance
		localModeBtn.Importance = widget.MediumImportance
		localModeBtn.Refresh()
		remoteModeBtn.Refresh()
		updatePreview()
	}

	// 输入变化事件
	sshCmdEntry.OnChanged = func(_ string) { updatePreview() }
	localPortEntry.OnChanged = func(_ string) { updatePreview() }
	remotePortEntry.OnChanged = func(_ string) { updatePreview() }

	// 按钮
	var connectBtn, disconnectBtn *widget.Button

	connectBtn = widget.NewButton("建立隧道", func() {
		info, err := parseSSHCommand(sshCmdEntry.Text)
		if err != nil {
			dialog.ShowError(fmt.Errorf("请输入有效的SSH命令"), myWindow)
			return
		}

		password := passwordEntry.Text
		if password == "" {
			dialog.ShowError(fmt.Errorf("请输入密码"), myWindow)
			return
		}

		local := localPortEntry.Text
		remote := remotePortEntry.Text
		sshAddr := fmt.Sprintf("%s:%s", info.Domain, info.Port)

		connectBtn.Disable()
		statusLabel.SetText("状态: 正在连接...")

		go func() {
			var connErr error
			if isLocalMode {
				connErr = tunnel.StartLocalForward(sshAddr, info.User, password, local, remote)
			} else {
				connErr = tunnel.StartRemoteForward(sshAddr, info.User, password, local, remote)
			}

			if connErr != nil {
				dialog.ShowError(connErr, myWindow)
				statusLabel.SetText("状态: 连接失败")
				connectBtn.Enable()
			} else {
				statusLabel.SetText("状态: 已连接 ✓ (隧道运行中)")
				statusLabel.Importance = widget.SuccessImportance
				statusLabel.Refresh()
				disconnectBtn.Enable()
			}
		}()
	})
	connectBtn.Importance = widget.HighImportance

	disconnectBtn = widget.NewButton("断开连接", func() {
		tunnel.Stop()
		statusLabel.SetText("状态: 已断开")
		statusLabel.Importance = widget.LowImportance
		statusLabel.Refresh()
		connectBtn.Enable()
		disconnectBtn.Disable()
	})
	disconnectBtn.Importance = widget.DangerImportance
	disconnectBtn.Disable()

	// 布局
	content := container.NewVBox(
		widget.NewCard("SSH 连接", "",
			container.NewVBox(
				widget.NewLabel("SSH命令:"),
				sshCmdEntry,
				widget.NewLabel("SSH密码:"),
				passwordEntry,
			),
		),
		widget.NewCard("转发模式", "",
			container.NewGridWithColumns(2, localModeBtn, remoteModeBtn),
		),
		widget.NewCard("端口配置", "",
			container.NewGridWithColumns(4,
				widget.NewLabel("本地端口:"),
				localPortEntry,
				widget.NewLabel("远程端口:"),
				remotePortEntry,
			),
		),
		previewLabel,
		container.NewHBox(
			widget.NewLabel(""),
			connectBtn,
			disconnectBtn,
			widget.NewLabel(""),
		),
		statusLabel,
		widget.NewCard("代理设置命令 (可复制)", "",
			container.NewVBox(
				proxyHintEntry,
				widget.NewButton("刷新代理端口", func() {
					port := remotePortEntry.Text
					proxyHintEntry.SetText(fmt.Sprintf("export http_proxy=http://127.0.0.1:%s\nexport https_proxy=http://127.0.0.1:%s", port, port))
				}),
			),
		),
	)

	myWindow.SetContent(container.NewScroll(content))
	myWindow.ShowAndRun()
}
