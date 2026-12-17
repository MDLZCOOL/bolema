# 构建与发布

## 自动构建

推送分支、创建或更新 PR、推送以 v 开头的标签，以及在 Actions 页面手动运行 CI，都会触发三组原生构建。Linux AMD64、Linux ARM64 和 Windows x64 各自安装依赖，构建网页，运行 Go 测试和静态检查，再打包并解压。浏览器测试直接启动解压后的程序，使用独立空库，不连接真实直播间。Linux AMD64 额外检查格式、依赖和数据竞争。

在 Actions → CI → 对应运行记录 → Artifacts 中下载 **bo-le-ma-verified**。三个目标全部通过后才会生成这个合集，默认保留 30 天。单平台测试包保留 7 天。合集包含两个 Linux tar.gz、一个 Windows zip 和 SHA256SUMS。FFmpeg 需自行安装。

在解压合集的目录中运行 `sha256sum -c SHA256SUMS`，或在 PowerShell 使用 `Get-FileHash *.zip,*.tar.gz -Algorithm SHA256` 对照文件校验值。

## 版本标签

1. 在 src/web 目录运行 `npm version 0.2.1 --no-git-tag-version`（版本仅为示例），更新 CHANGELOG 并提交版本文件。
2. 确认目标提交的分支检查通过，再为该提交创建并推送同版本标签，例如 `v0.2.1`。标签与 src/web/package.json 不符时构建会失败。
3. 标签对应的三个平台测试通过后，CI 会校验 SHA256SUMS，创建 GitHub Release，自动生成发布说明并附上三个安装包及校验文件。带连字符的版本（如 v0.2.0-rc.1）标为预发布，不更新 Latest。普通分支、PR 和手动运行只构建测试，不发布。

发布后可在 Releases 中补充说明。已有同名版本不会自动覆盖。测试发布请使用新的 RC 标签，不要移动已发布的标签。

## 发布检查表

- [ ] 确认版本、CHANGELOG、许可证及第三方代码和图片的来源。确认应用名称、仓库地址和维护者信息。
- [ ] 检查暂存清单与 Git 历史，排除数据目录、密钥、个人路径、真实房间、签名链接和本地构建产物。
- [ ] 在全新工作目录安装依赖并构建。运行 Go、浏览器和依赖检查。确认 GitHub Actions 在实际仓库中通过。
- [ ] 在 GitHub 启用私密漏洞报告、依赖告警和主分支保护。
- [ ] 用隔离目录验证新安装、老版本升级和回滚。在各目标系统和架构的代表设备上确认录制、停止、回放和剩余空间保护。
- [ ] 确认发布版本后创建版本标签。发布 Linux ARM64、Linux AMD64 和 Windows x64 文件时一并提供 LICENSE、NOTICE、第三方声明和 SHA-256 校验值。FFmpeg 单独安装。
