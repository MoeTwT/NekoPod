# 构建

Linux x86_64，安装 Podman、Go 1.26.11+、npm、Node.js 22.12+、ImageMagick、GNU tar、curl 与 Bash。运行前确认 rootless Podman 可用。执行 `./build.sh` 和 `./tests/package.sh`。执行 `go test -race ./...` 与 `go vet ./...` 做额外检查。

- `build/Containerfile` 使用固定摘要的 Go 镜像。主机按 go.mod 和 go.sum 将依赖放入临时构建目录。Go 控制服务、CGI、探针和两个 xtables 扩展在无网络构建容器中编译。编译缓存为本机命名卷 nekopod-gocache。受 NoNewPrivs 限制的桌面会话可通过已有用户级 systemd 启动 rootless Podman。
- `build/runtime.sh` 从第三方静态发行版获取 Podman 运行时，校验 SHA-256 并选取依赖。当前没有自行从源码编译 Podman。见 [组件清单](THIRD_PARTY.md)。
- 前端在构建机执行 npm ci、vue-tsc 和 Vite，锁文件固定依赖。图标由 ImageMagick 转换。构建环境需要访问软件源，NAS 安装无需在线下载构建依赖。
- 版本来自 VERSION。输出为 dist 中的版本化 SPK、固定名副本、独立引擎包和 SHA256SUMS。不得把 dist、.work、密钥或本地配置加入 Git。
