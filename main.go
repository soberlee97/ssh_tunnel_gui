package main

import (
	"fmt"
	"io"
	"net"
	"regexp"
	"sync"

	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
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
// 本地端口 -> SSH服务器 -> 远程目标
func (t *Tunnel) StartLocalForward(sshAddr, user, password, localPort, remotePort string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.running {
		return fmt.Errorf("隧道已在运行")
	}

	// SSH客户端配置
	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // 生产环境应验证主机密钥
	}

	// 连接SSH服务器
	client, err := ssh.Dial("tcp", sshAddr, config)
	if err != nil {
		return fmt.Errorf("SSH连接失败: %v", err)
	}
	t.client = client

	// 监听本地端口
	listener, err := net.Listen("tcp", "127.0.0.1:"+localPort)
	if err != nil {
		client.Close()
		return fmt.Errorf("监听本地端口失败: %v", err)
	}
	t.listener = listener
	t.running = true

	// 处理连接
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

				// 通过SSH连接到远程端口
				remoteConn, err := client.Dial("tcp", "127.0.0.1:"+remotePort)
				if err != nil {
					return
				}
				defer remoteConn.Close()

				// 双向数据转发
				go io.Copy(remoteConn, localConn)
				io.Copy(localConn, remoteConn)
			}(conn)
		}
	}()

	return nil
}

// StartRemoteForward 启动远程端口转发 (-R)
// 远程端口 -> SSH服务器 -> 本地目标
func (t *Tunnel) StartRemoteForward(sshAddr, user, password, localPort, remotePort string) error {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.running {
		return fmt.Errorf("隧道已在运行")
	}

	// SSH客户端配置
	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.Password(password),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	// 连接SSH服务器
	client, err := ssh.Dial("tcp", sshAddr, config)
	if err != nil {
		return fmt.Errorf("SSH连接失败: %v", err)
	}
	t.client = client

	// 在远程服务器上监听端口
	listener, err := client.Listen("tcp", "0.0.0.0:"+remotePort)
	if err != nil {
		client.Close()
		return fmt.Errorf("远程监听失败: %v", err)
	}
	t.listener = listener
	t.running = true

	// 处理连接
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

				// 连接本地端口
				localConn, err := net.Dial("tcp", "127.0.0.1:"+localPort)
				if err != nil {
					return
				}
				defer localConn.Close()

				// 双向数据转发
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
	var mainWindow *walk.MainWindow
	var sshCmdEdit, passwordEdit, localPortEdit, remotePortEdit *walk.LineEdit
	var statusLabel, previewLabel *walk.Label
	var proxyHintEdit *walk.TextEdit
	var localModeRB, remoteModeRB *walk.RadioButton
	var connectBtn, disconnectBtn *walk.PushButton

	// 更新命令预览
	updatePreview := func() {
		info, err := parseSSHCommand(sshCmdEdit.Text())
		if err != nil {
			previewLabel.SetText("命令预览: 请输入有效的SSH命令")
			return
		}

		local := localPortEdit.Text()
		remote := remotePortEdit.Text()
		var cmd string

		if localModeRB.Checked() {
			cmd = fmt.Sprintf("本地 %s -> SSH -> 远程 %s (%s)",
				local, remote, info.Domain)
		} else {
			cmd = fmt.Sprintf("远程 %s -> SSH -> 本地 %s (%s)",
				remote, local, info.Domain)
		}
		previewLabel.SetText("转发路径: " + cmd)
		
		// 更新代理提示 - 使用远程端口
		if proxyHintEdit != nil {
			proxyHintEdit.SetText(fmt.Sprintf("export http_proxy=http://127.0.0.1:%s\r\nexport https_proxy=http://127.0.0.1:%s", remote, remote))
		}
	}

	err := MainWindow{
		AssignTo: &mainWindow,
		Title:    "SSH 端口转发工具 (无需外部依赖)",
		MinSize:  Size{Width: 480, Height: 420},
		Size:     Size{Width: 480, Height: 420},
		Layout:   VBox{MarginsZero: false},
		Children: []Widget{
			GroupBox{
				Title:  "SSH 连接",
				Layout: Grid{Columns: 2},
				Children: []Widget{
					Label{Text: "SSH命令:"},
					LineEdit{
						AssignTo:    &sshCmdEdit,
						ToolTipText: "如: ssh -p 49670 root@xxx.aigate.cc",
						OnTextChanged: func() {
							updatePreview()
						},
					},



					Label{Text: "SSH密码:"},
					LineEdit{
						AssignTo:     &passwordEdit,
						PasswordMode: true,
					},
				},
			},

			GroupBox{
				Title:  "转发模式",
				Layout: HBox{},
				Children: []Widget{
					RadioButton{
						AssignTo:  &localModeRB,
						Text:      "本地转发 (-L): 远程 → 本地",
						Value:     true,
						OnClicked: updatePreview,
					},
					RadioButton{
						AssignTo:  &remoteModeRB,
						Text:      "远程转发 (-R): 本地 → 远程",
						OnClicked: updatePreview,
					},
				},
			},

			GroupBox{
				Title:  "端口配置",
				Layout: Grid{Columns: 4},
				Children: []Widget{
					Label{Text: "本地端口:"},
					LineEdit{
						AssignTo:      &localPortEdit,
						Text:          "26666",
						OnTextChanged: updatePreview,
					},
					Label{Text: "远程端口:"},
					LineEdit{
						AssignTo:      &remotePortEdit,
						Text:          "26666",
						OnTextChanged: func() {
							updatePreview()
							if proxyHintEdit != nil {
								port := remotePortEdit.Text()
								proxyHintEdit.SetText(fmt.Sprintf("export http_proxy=http://127.0.0.1:%s\r\nexport https_proxy=http://127.0.0.1:%s", port, port))
							}
						},
					},
				},
			},

			Label{
				AssignTo: &previewLabel,
				Text:     "转发路径: --",
			},

			Composite{
				Layout: HBox{},
				Children: []Widget{
					HSpacer{},
					PushButton{
						AssignTo: &connectBtn,
						Text:     "建立隧道",
						OnClicked: func() {
							info, err := parseSSHCommand(sshCmdEdit.Text())
							if err != nil {
								walk.MsgBox(mainWindow, "错误", "请输入有效的SSH命令", walk.MsgBoxIconError)
								return
							}

							password := passwordEdit.Text()
							if password == "" {
								walk.MsgBox(mainWindow, "错误", "请输入密码", walk.MsgBoxIconError)
								return
							}

							local := localPortEdit.Text()
							remote := remotePortEdit.Text()
							sshAddr := fmt.Sprintf("%s:%s", info.Domain, info.Port)

							// 禁用按钮，显示连接中
							connectBtn.SetEnabled(false)
							statusLabel.SetText("状态: 正在连接...")

							go func() {
								var err error
								if localModeRB.Checked() {
									err = tunnel.StartLocalForward(sshAddr, info.User, password, local, remote)
								} else {
									err = tunnel.StartRemoteForward(sshAddr, info.User, password, local, remote)
								}

								mainWindow.Synchronize(func() {
									if err != nil {
										walk.MsgBox(mainWindow, "连接失败", err.Error(), walk.MsgBoxIconError)
										statusLabel.SetText("状态: 连接失败")
										connectBtn.SetEnabled(true)
									} else {
										statusLabel.SetText("状态: 已连接 ✓ (隧道运行中)")
										disconnectBtn.SetEnabled(true)
									}
								})
							}()
						},
					},
					PushButton{
						AssignTo: &disconnectBtn,
						Text:     "断开连接",
						Enabled:  false,
						OnClicked: func() {
							tunnel.Stop()
							statusLabel.SetText("状态: 已断开")
							connectBtn.SetEnabled(true)
							disconnectBtn.SetEnabled(false)
						},
					},
					HSpacer{},
				},
			},

			Label{
				AssignTo:  &statusLabel,
				Text:      "状态: 未连接",
				TextColor: walk.RGB(0, 100, 200),
			},

				GroupBox{
				Title:  "代理设置命令 (可复制)",
				Layout: VBox{},
				Children: []Widget{
					TextEdit{
						AssignTo: &proxyHintEdit,
						Text:     "export http_proxy=http://127.0.0.1:26666\r\nexport https_proxy=http://127.0.0.1:26666",
						ReadOnly: true,
						MinSize:  Size{Height: 50},
						MaxSize:  Size{Height: 50},
					},
					PushButton{
						Text: "刷新代理端口",
						OnClicked: func() {
							if proxyHintEdit != nil && remotePortEdit != nil {
								port := remotePortEdit.Text()
								proxyHintEdit.SetText(fmt.Sprintf("export http_proxy=http://127.0.0.1:%s\r\nexport https_proxy=http://127.0.0.1:%s", port, port))
							}
						},
					},
				},
			},
		},
	}.Create()

	if err != nil {
		panic(err)
	}

	localModeRB.SetChecked(true)
	
	// 初始化代理提示端口
	if proxyHintEdit != nil && remotePortEdit != nil {
		port := remotePortEdit.Text()
		proxyHintEdit.SetText(fmt.Sprintf("export http_proxy=http://127.0.0.1:%s\r\nexport https_proxy=http://127.0.0.1:%s", port, port))
	}
	
	mainWindow.Run()
}
