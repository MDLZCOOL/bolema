# 部署

从 [Releases](https://github.com/MDLZCOOL/bolema/releases) 下载对应的压缩包并解压。录制前请安装 [FFmpeg](https://ffmpeg.org/download.html)，在终端运行 `ffmpeg -version` 确认安装成功。

## 预编译

| 系统 | 压缩包后缀 | 启动方式 |
| --- | --- | --- |
| Windows x64 | `windows-amd64.zip` | 双击 `bolema.exe` |
| Windows ARM64 | `windows-arm64.zip` | 双击 `bolema.exe` |
| Windows x86（32 位） | `windows-i386.zip` | 双击 `bolema.exe` |
| Linux x86_64 | `linux-amd64.tar.gz` | 在解压目录运行 `./bolema` |
| Linux ARM64（aarch64） | `linux-arm64.tar.gz` | 在解压目录运行 `./bolema` |
| Linux ARMv7（armv7l） | `linux-arm.tar.gz` | 在解压目录运行 `./bolema` |
| Linux RISC-V 64（riscv64） | `linux-riscv64.tar.gz` | 在解压目录运行 `./bolema` |
| Linux x86（i386 / i686） | `linux-i386.tar.gz` | 在解压目录运行 `./bolema` |

Linux 可用 `uname -m` 查看架构。手动启动后请保持终端打开，按 `Ctrl+C` 停止服务。

## 首次登录

本机打开 [管理页面](http://127.0.0.1:17321/)。同一局域网内的其他设备请使用终端显示的「内网访问」地址。

使用 `admin` / `password` 登录，可前往「系统设置」- 「登录与安全」修改密码。

默认开放局域网访问。仅限本机使用时，启动时加上 `-lan off`。端口被占用时可用 `-port 17322` 更换端口。

## Linux 开机自启（可选的）

在解压目录执行以下命令。若已手动运行，请先停止程序。要沿用原配置，请在启动服务前将原 `data/` 目录的内容复制到 `~/.local/share/bolema/data/`。

```bash
install -d -m 700 ~/.local/share/bolema/{bin,data} ~/.config/systemd/user
install -m 755 ./bolema ~/.local/share/bolema/bin/
install -m 644 deploy/bolema.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now bolema
sudo loginctl enable-linger "$USER"
```

运行 `journalctl --user -u bolema -n 20` 查看启动地址和日志。
