<h1 align="center">「播了吗」</h1>

<p align="center">
  <a href="https://github.com/MDLZCOOL/bolema/actions/workflows/ci.yml"><img src="https://github.com/MDLZCOOL/bolema/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <a href="https://github.com/MDLZCOOL/bolema/releases/latest"><img src="https://img.shields.io/github/v/release/MDLZCOOL/bolema.svg" alt="GitHub Release"></a>
</p>

<p align="center">一款轻量级、自托管的直播监控与录制工具，支持B站开播提醒、自动录制、弹幕保存及录像管理。</p>

<p align="center">
<a href="docs/screenshots/overview.png"><img src="docs/screenshots/overview.png" width="32%" alt="概览"></a>
<a href="docs/screenshots/streamers.png"><img src="docs/screenshots/streamers.png" width="32%" alt="主播管理"></a>
<a href="docs/screenshots/library.png"><img src="docs/screenshots/library.png" width="32%" alt="录像库"></a>
<br>
<a href="docs/screenshots/history.png"><img src="docs/screenshots/history.png" width="32%" alt="历史记录"></a>
<a href="docs/screenshots/analytics.png"><img src="docs/screenshots/analytics.png" width="32%" alt="数据统计"></a>
<a href="docs/screenshots/settings.png"><img src="docs/screenshots/settings.png" width="32%" alt="系统设置"></a>
</p>

把「播了吗」运行在常开的电脑、家庭服务器或单板机上，用浏览器管理主播、接收开播/下播提醒、录制直播内容、回看录像和弹幕。

## 功能

- **按主播管理**：粘贴直播间链接，分别控制监控、开播提醒、自动录制和弹幕。
- **低负载录制**：通过 FFmpeg 直接将音视频流封装为 MP4。可配置全局画质、单主播画质和编码偏好，查看实际分辨率、帧率和文件大小。
- **本地录像库**：播放、下载和删除录像，回放或下载 XML 弹幕。通过活跃日历和月度趋势查看录制时长。
- **灵活存储**：选择已挂载的存储盘和目录，设置预留空间。
- **消息通知**：支持 Server酱、BotTalk、PushPlus、Bark、Telegram 和 Webhook。

## 平台

| 站点         | 网址              | 支持情况 | Cookie |
| :----------- | :---------------- | :------- | :----- |
| 哔哩哔哩直播 | live.bilibili.com | ✅ 支持   | ✅ 支持 |

## 部署

[查看文档](docs/deployment.md)
