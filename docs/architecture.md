# 架构与数据流

浏览器使用同源 HTTP API。Go 进程负责持久化、轮询、任务生命周期和文件访问。Node.js 只参与前端开发与构建。

```mermaid
flowchart LR
  UI[Web 管理端] --> API[Go HTTP 服务]
  API --> Auth[登录与会话]
  API --> Catalog[主播和任务目录]
  Catalog --> DB[(SQLite)]
  Catalog --> Bili[B 站状态检测]
  Catalog --> Push[消息推送]
  Catalog --> Job[录制任务]
  Job --> FF[FFmpeg]
  FF --> MP4[MP4 文件]
  Job --> XML[XML 弹幕]
```

## 代码入口

`src/cmd/bolema/main.go` 调用 `src/app.Run`。下表中的 Go 文件位于 `src/app`。前端构建由 `src/web/embed.go` 嵌入。

| 文件 | 关注点 |
| --- | --- |
| server.go、auth.go | 启动参数、内嵌页面、来源检查和管理会话 |
| storage.go、bili_login.go | SQLite、凭证存储及扫码登录 |
| catalog.go、rooms.go | 轮询、状态更新、操作校验和录像路由 |
| quality.go、recorder.go、flv.go | 选流、容器封装、视频探测和任务取消 |
| danmu.go、chat_capture.go | 弹幕连接、解析与归档 |
| destination.go、disk_linux.go、disk_windows.go | 目录验证、挂载识别和容量查询 |
| src/web/src/model.ts、src/web/src/main.tsx | 前端数据模型、服务端快照和页面交互 |

## 维护时需保留的行为

1. 同一主播同时只运行一个录制任务。手动停止携带场次和任务时间，防止旧操作终止新任务。
2. 取流返回的档位可能与请求不同。录像详情展示实际值。FFmpeg 使用流复制，避免实时转码。
3. 开始录制时固定存储位置。切换路径后，历史记录继续使用原位置。升级前未保存位置的记录使用默认 recordings 目录。
4. 登录管理端和登录 B 站是两个独立流程。浏览器通过受保护的接口管理平台配置，媒体按录像 ID 查找。
