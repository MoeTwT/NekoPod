# NekoPod

[繁體中文](README.zh-TW.md) · [English](README.en.md) · [构建](docs/BUILD.md) · [安装](docs/INSTALL.md) · [兼容性](docs/COMPATIBILITY.md) · [路线图](docs/ROADMAP.md)

在群晖 DSM 桌面管理独立的 Podman 容器。运行环境自带 Podman 5.8.11、crun、conmon、Netavark 和 Aardvark DNS。无需运行 Docker Engine，独立存放容器及镜像。

**早期预览，只建议用于隔离测试。** 当前验证环境为 RR 引导的模拟 SA6400、DSM 7.3.2、x86_64、cgroup v1。此机型内核缺少 seccomp、pids 控制器和 CPU CFS 配额，务必只运行可信镜像。首次安装需要管理员单独校验并初始化特权服务。请先看[风险与卸载步骤](docs/INSTALL.md)。

## 两种运行模式

- **原生模式**直接使用 DSM 内核，默认开启。
- **[增强模式](docs/ENHANCED.md)** 使用独立的 KVM 虚拟机和 Podman 6.2.1，支持 seccomp、CPU 硬配额、进程数上限和 TCP 端口映射。按需启动，独立数据盘，切换视图不会停止另一侧的容器。

## 可以使用

- DSM HTTPS 管理员登录，查看引擎状态、容器、镜像、网络及命名卷。
- 按完整镜像名拉取，支持单次 HTTP / HTTPS / SOCKS5 代理配置。新建容器支持内存限制、CPU 权重、TCP 端口、命名卷、环境变量和启动参数。
- 启动、停止、重启、暂停、恢复、日志、统计与删除。支持独立 CLI 和专用网络。
- 管理界面使用简体中文，浅色、深色和跟随系统三种外观。
- [原生 Pod](docs/KERNEL.md) 支持共享网络、发布端口、加入成员、启停和空组删除。
- [只读 MCP](docs/MCP.md) 支持限时授权、查询汇总和即时撤销。

Compose、Docker 迁移、完整代理管理、内置 AI、MCP 写操作、备份、自动更新和其他机型仍在开发计划中。功能边界见[需求清单](docs/REQUIREMENTS.md)。

## 开发

在 Linux x86_64 上准备 rootless Podman、Go、Node.js、npm 和 ImageMagick。

```sh
go test -race ./...
./build.sh
./tests/package.sh
```

构建输出保存在 `dist/`，不纳入 Git。更多内容见 [构建说明](docs/BUILD.md) 和 [测试清单](docs/TESTING.md)。

MoeTwT · 开发协作 OpenAI Codex · [AGPL-3.0](LICENSE) · [第三方组件](docs/THIRD_PARTY.md)
