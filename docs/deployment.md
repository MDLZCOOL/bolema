# 部署与维护

## 在树莓派上安装

以下示例适用于 64 位 Raspberry Pi OS。先安装 FFmpeg，并在项目根目录按 README 构建前端。可以在另一台电脑交叉编译，再将程序复制到树莓派。

```sh
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/bo-le-ma .
```

Linux x86-64 使用 `GOARCH=amd64`。在目标机器上以普通用户执行以下命令，假定当前目录包含构建产物和仓库中的 deploy 目录。

```sh
install -d -m 700 ~/.local/share/bo-le-ma/{bin,data} ~/.config/systemd/user
install -m 755 bin/bo-le-ma ~/.local/share/bo-le-ma/bin/
install -m 644 deploy/bo-le-ma.service ~/.config/systemd/user/
systemctl --user daemon-reload
systemctl --user enable --now bo-le-ma
systemctl --user status bo-le-ma
```

如需用户退出后继续运行，可由管理员执行 `sudo loginctl enable-linger "$USER"`。查看日志用 `journalctl --user -u bo-le-ma -n 100`。日志分享前请脱敏。

## 首次访问与内网

默认只绑定 127.0.0.1。无桌面设备可从自己的电脑建立 SSH 隧道，将命令中的用户名和主机名替换为真实值。

```sh
ssh -N -L 17321:127.0.0.1:17321 user@raspberrypi.local
```

访问 http://127.0.0.1:17321/ 并修改初始密码。可继续使用隧道。需要同网段访问时，执行 `systemctl --user edit bo-le-ma`，填写以下内容，将示例地址替换为设备的私有 IPv4 地址。

```ini
[Service]
ExecStart=
ExecStart=%h/.local/share/bo-le-ma/bin/bo-le-ma -port 17321 -lan 192.168.1.50 -data %h/.local/share/bo-le-ma/data
```

执行 `systemctl --user restart bo-le-ma`。通过设备 IP 和端口直接访问。服务会检查 Host、Origin 和客户端地址，仅允许同一 /24 网段的内网客户端。内网直连使用 HTTP，请使用可信网络。不要设置公网端口映射。

## 存储、备份与升级

- 默认录制在数据目录下的 `recordings/`。外接盘或 NAS 需先由操作系统挂载，再为服务用户授予目标目录的读写权限。选择绝对路径后点击「验证并保存」。
- 切换位置仅影响新任务。旧目录须保持可访问，重新挂载时尽量保留原路径。空间低于预留值会停止录制，旧文件不会自动删除。
- 升级前先等待录制结束，停止服务，备份完整数据目录（包括 `integrations.db` 和 `integrations.key`）、外部录像目录以及旧程序。将备份存放在私有位置。
- 替换程序后启动服务，检查登录、监控和旧录像播放。回滚时停止服务并恢复同一时间点的程序与数据备份。避免覆盖升级后新增的录像。

## 排查

| 现象 | 检查项 |
| --- | --- |
| 构建提示缺少 web/dist/index.html | 先在根目录执行前端安装与构建 |
| 访问返回 403 | 确认直接使用绑定的 IP 和端口，检查来源网段 |
| 无法开始录制 | 检查 FFmpeg、可用空间、挂载状态、权限和平台登录 |
| 实际画质低于设置 | 检查直播间实时可用档位、账号权限及降级开关 |
| 浏览器无法播放 H.265 | 下载到兼容播放器，或将后续录制偏好改为 H.264 |
