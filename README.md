<div align="center">

# 播了吗 · Bo Le Ma

轻量级、自托管的 B 站直播监控与自动录制工具。

[运行环境](#运行环境) · [快速开始](#快速开始) · [部署与备份](docs/deployment.md) · [开发指南](CONTRIBUTING.md) · [安全反馈](SECURITY.md)

</div>

![播了吗录制与存储界面，存储路径和容量为示例](docs/recording.png)

把播了吗运行在常开的电脑、家庭服务器或单板机上，用手机或电脑浏览器管理主播、接收开播提醒、回看录像和弹幕。录像保存在你指定的本地目录或已挂载的网络存储中。

## 可以做什么

- **按主播管理**　粘贴直播间链接，分别控制监控、开播提醒、自动录制和弹幕。关闭网页后服务继续运行。
- **低负载录制**　通过 FFmpeg 直接将音视频流封装为 MP4。可配置全局画质、单主播画质和编码偏好，查看实际分辨率、帧率和文件大小。
- **本地录像库**　播放、下载和删除录像，回放或下载配套 XML 弹幕。通过活跃日历和月度趋势查看录制时长。
- **灵活存储**　选择已挂载的存储盘和目录，设置预留空间。切换目录时保留旧文件的位置。
- **消息通知**　支持 Server酱、BotTalk、PushPlus、Bark、Telegram 和 Webhook。发送前可先预览消息。

目前仅支持哔哩哔哩直播。编码、画质和可获取的弹幕取决于直播源与账号权限。游客模式可直接使用，必要时前往「系统设置 → 平台账号」扫码登录。

## 运行环境

当前提供源码构建和原生运行方式。选择目标时，请按运行设备的操作系统和 CPU 架构判断。

| 运行环境 | 典型设备 | 验证情况 |
| --- | --- | --- |
| Linux ARM64 | 64 位树莓派、ARM 服务器 | 已交叉编译，已在树莓派上实测录制与停止 |
| Linux AMD64 | x86-64 迷你主机、个人电脑、服务器 | 已交叉编译，尚未实机验证录制 |
| Windows x64 | 台式机、笔记本 | 已验证本地构建、单元测试和浏览器操作，尚未实测长期录制 |

运行设备需要 FFmpeg 和可写的存储目录。仅通过浏览器管理时，无需在手机或电脑上安装录制程序。

## 快速开始

准备 Go 1.25.3 或更高版本、Node.js 22、npm 和 FFmpeg。将 FFmpeg 加入 PATH。以下命令从仓库根目录执行，适用于 Linux 和 Windows PowerShell。

```
npm --prefix src/web ci
npm --prefix src/web run build
go run ./src/cmd/bolema -data ./data
```

打开 [本机管理页](http://127.0.0.1:17321/)，首次使用账号 `admin` 和密码 `password`。**请立即在「系统设置 → 登录与安全」修改密码，再开放内网访问。**

1. 打开「主播管理」，添加你有权录制的 B 站直播间。
2. 到「录制与存储」检查目录、剩余容量和画质，默认预留 5 GB。
3. 打开主播的监控开关，按需要启用提醒或自动录制。录制结束后在「录像库」查看文件。

默认只监听本机。Linux 与 Windows 原生运行、远程访问、开机自启和升级步骤见[部署说明](docs/deployment.md)。请勿直接暴露到公网。

<details>
<summary>查看登录页</summary>

![登录界面](docs/login.png)

</details>

## 项目结构

| 位置 | 职责 |
| --- | --- |
| [src/cmd/bolema](src/cmd/bolema) | 程序入口 |
| [src/app](src/app) | HTTP 服务、登录、监控调度、取流、录制和本地存储 |
| [src/internal/platform](src/internal/platform) | 平台会话与凭证检查 |
| [src/internal/notify](src/internal/notify) | 消息模板、渠道适配与推送结果 |
| [src/web](src/web) | React、TypeScript、Vite 前端和浏览器测试 |
| [deploy](deploy) | systemd 用户服务示例 |

前端构建结果嵌入 Go 程序，运行时无需 Node.js。SQLite 存储配置和目录索引，媒体文件单独保存。详见[架构说明](docs/architecture.md)。

## 自动构建与测试

推送版本标签后，CI 会在测试通过时自动创建 [GitHub Release](https://github.com/MDLZCOOL/bolema/releases) 并生成发布说明。带 RC 标记的版本作为预发布提供。

每次分支推送、拉取请求和版本标签都会在三个目标平台上分别构建、解压并测试程序。全部通过后，可在 GitHub Actions 对应运行记录中下载 `bo-le-ma-verified`。详见[版本校验与发布流程](docs/release.md)。

## 参与开发

请先阅读[贡献指南](CONTRIBUTING.md)和[变更记录](CHANGELOG.md)。界面截图来自隔离演示环境，磁盘数据为示例。

## 致谢与许可

取流和录制方案参考了 [Bililive-go](https://github.com/bililive-go/bililive-go) 和 [DouyinLiveRecorder](https://github.com/ihmily/DouyinLiveRecorder)，推送设计参考了 [青龙](https://github.com/whyour/qinglong)。界面设计受到 [WorkBuddy Manager](https://github.com/ithtelab/workbuddy-manager)、[linux-do/cdk](https://github.com/linux-do/cdk) 和 [Kitty Network](https://kitty.fo/dashboard) 的启发。

本项目采用 [Apache-2.0](LICENSE)。请保留 [NOTICE](NOTICE) 并查看[第三方声明](THIRD_PARTY_NOTICES.md)。FFmpeg 由使用者另行安装。请遵守平台规则，仅录制和使用获得授权的内容。
