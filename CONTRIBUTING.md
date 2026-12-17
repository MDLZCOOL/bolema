# 贡献指南

## 本地开发

使用 Go 1.25.3 或更高版本和 Node.js 22。运行以下命令，先生成嵌入后端的网页，再启动使用独立数据目录的服务。

```sh
npm --prefix src/web ci
npm --prefix src/web run build
go run ./src/cmd/bolema -data ./data
```

前端开发可另开终端执行 `npm --prefix src/web run dev`，使用 http://127.0.0.1:5173/ 。代理转发到 127.0.0.1:17321。修改前端后，重新构建并重启 Go 服务才能更新嵌入页面。

## 提交前验证

```sh
go test ./...
go vet ./...
go mod verify
npm --prefix src/web run smoke
```

Windows 默认使用 Edge。Linux 首次运行浏览器测试前，在 src/web 目录执行 `npx playwright install --with-deps chromium`。安装 GNU Make 的 Linux 环境也可执行 `make setup` 和 `make test`。

冒烟测试使用临时数据目录和随机本机端口。默认单元测试不录制真实直播。若要测试真实录制，仅对有权录制的房间设置环境变量 `BOLEMA_TEST_ROOM`，确认已安装 FFmpeg 且临时盘有足够空间，执行 `go test -count=1 -run TestCaptureLive ./src/app`，完成后取消该环境变量。

## 代码与评审

- 后端使用 gofmt，保持平台请求、推送和录制职责清晰。涉及并发的改动需覆盖停止、失败和重启路径。
- 前端保持 TypeScript 严格检查。验证手机宽度、深浅主题和键盘操作。新增界面文本使用简体中文。
- 每次提交聚焦一个问题，例如 `fix(recorder): 防止停止后重复启动`。说明影响、复现步骤和验证结果。变更持久化格式时提供旧数据兼容测试和回滚说明。
- 依赖变更须提交锁文件，构建后运行 `node scripts/notices.cjs`，检查并补充第三方许可。提交贡献时应有权按本仓库 Apache-2.0 许可提供该内容。
- 不要上传真实用户数据。安全问题请遵循 [SECURITY.md](SECURITY.md)。
