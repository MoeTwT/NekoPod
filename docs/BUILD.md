# 构建

Linux x86_64，安装 Podman、Go 1.26.11+、npm、Node.js 22.12+、ImageMagick、GNU tar、curl 与 Bash。运行前确认 rootless Podman 可用。执行 `./build.sh` 和 `./tests/package.sh`。执行 `go test -race ./...` 与 `go vet ./...` 做额外检查。

- `build/Containerfile` 使用固定摘要的 Go 镜像。主机按 go.mod 和 go.sum 将依赖放入临时构建目录。Go 控制服务、CGI、探针和两个 xtables 扩展在无网络构建容器中编译。编译缓存为本机命名卷 nekopod-gocache。受 NoNewPrivs 限制的桌面会话可通过已有用户级 systemd 启动 rootless Podman。
- `build/runtime.sh` 从第三方静态发行版获取 Podman 运行时，校验 SHA-256 并选取依赖。当前没有自行从源码编译 Podman。见 [组件清单](THIRD_PARTY.md)。
- 前端在构建机执行 npm ci、vue-tsc 和 Vite，锁文件固定依赖。图标由 ImageMagick 转换。构建环境需要访问软件源，NAS 安装无需在线下载构建依赖。
- 版本来自 VERSION。输出为 dist 中的版本化 SPK、固定名副本、独立引擎包和 SHA256SUMS。不得把 dist、.work、密钥或本地配置加入 Git。

## 自动预发布

向 `codex/**` 推送时运行质量检查、打包和模拟发布测试。PR 仅运行只读质量检查。主仓库 main 的新预览版本通过检查后，工作流核对当前提交和 VERSION，再创建 `v<完整版本>` 轻量标签。自动发布只接受 0.x 预览，CHANGELOG 的首条版本必须一致。相同标签对应其他提交时不会移动标签或重新发布。

同一工作流从标签重新检出，核对提交 SHA，重新构建 SPK、五个平台的 MCP 包和分发资料。只有打标签和发布的任务拥有 contents: write 权限。发布任务验证清单，将附件传入草稿，整批下载逐字节比较，验证后发布为 Pre-release。已发布的版本不会覆盖。失败时可对相同 main 提交重跑工作流。若代码已经改变，请递增版本和构建号。不要把 NAS 地址、密钥或测试账号放入仓库变量。

本地运行 `./build.sh && ./tests/package.sh && ./build/mcp.sh && python3 build/distribution.py && ./tests/publish.sh`。请先移走上次生成的 dist/release 目录。模拟测试不访问 GitHub。GitHub Release 的 SHA256SUMS 是标签构建的清单，本地另行构建的产物请使用本地清单。
