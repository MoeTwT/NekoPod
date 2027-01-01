# 构建

Linux x86_64，安装 Podman、Go 1.24+、npm、Node.js 22.12+、ImageMagick、GNU tar、curl 与 Bash。运行前确认 rootless Podman 可用。执行 `./build.sh` 和 `./tests/package.sh`。执行 `go test -race ./...` 与 `go vet ./...` 做额外检查。

- `build/Containerfile` 使用固定摘要的 Go 镜像。Go 控制服务、CGI、探针和两个 xtables 扩展在无网络构建容器中编译。编译缓存为本机命名卷 nekopod-gocache。受 NoNewPrivs 限制的桌面会话可通过已有用户级 systemd 启动 rootless Podman。
- `build/runtime.sh` 从第三方静态发行版获取 Podman 运行时，校验 SHA-256 并选取依赖。当前没有自行从源码编译 Podman。见 [组件清单](THIRD_PARTY.md)。
- 前端在构建机执行 npm ci、vue-tsc 和 Vite，锁文件固定依赖。图标由 ImageMagick 转换。构建环境需要访问软件源，NAS 安装无需在线下载构建依赖。
- 版本来自 VERSION。输出为 dist 中的版本化 SPK、固定名副本、独立引擎包和 SHA256SUMS。不得把 dist、.work、密钥或本地配置加入 Git。

## 增强引擎

完成本次源码的 ./build.sh 后，运行 ./build/enhanced.sh 和 ./tests/enhanced.sh。需要 cpio。输出为 dist 中单独的增强组件压缩包和校验文件，原生 SPK 可独立使用。构建校验 Alpine 迷你根文件系统的摘要，使用 APK 签名校验，并比对 build/vm 目录下的两份组件锁定清单。上游包变更后需要人工核对更新。当前构建没有可重复的逐字节输出保证。

在支持 KVM 的开发机上，可新建空白的私有实验目录，创建其中的 data 和 enhanced 子目录，并创建空文件 lab-only。将已校验的增强组件解压至 enhanced。设置 NEKOPOD_KVM_LAB 为此实验目录绝对路径后运行 go test -count=1 -v ./cmd/helper -run TestVMIntegration。可选设置 NEKOPOD_LAB_PROXY 为虚拟机可达的无凭据代理地址，测试 BusyBox 拉取、容器配额、回环端口 39377、停启恢复和清理。禁止指向现有引擎数据目录。
