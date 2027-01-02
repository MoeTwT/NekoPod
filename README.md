# NekoPod

[繁體中文](README.zh-TW.md) · [English](README.en.md) · [构建](docs/BUILD.md) · [安装](docs/INSTALL.md) · [兼容性](docs/COMPATIBILITY.md) · [路线图](docs/ROADMAP.md)

在群晖 DSM 桌面管理独立的 Podman 容器。运行环境自带 Podman 5.8.11、crun、conmon、Netavark 和 Aardvark DNS。无需运行 Docker Engine，独立存放容器及镜像。

**早期预览，只建议用于隔离测试。** 当前验证环境为 RR 引导的模拟 SA6400、DSM 7.3.2、x86_64、cgroup v1。此机型内核缺少 seccomp、pids 控制器和 CPU CFS 配额，务必只运行可信镜像。首次安装需要管理员单独校验并初始化特权服务。请先看[风险与卸载步骤](docs/INSTALL.md)。

[下载开发预览](https://github.com/MoeTwT/NekoPod/releases) · [同步更新本机管理程序](docs/INSTALL.md#同步更新本机管理程序)

## 可以使用

- [DSM 管理入口](docs/INSTALL.md#管理入口)支持局域网 IP 直连或 HTTPS 域名。拒绝公网 IP 直连和 HTTP 域名。管理员可查看引擎状态、容器、镜像、网络及命名卷。
- 支持[推送本地镜像](docs/USER_GUIDE.md#推送本地镜像)、查看清单摘要与取消任务。
- [Compose 项目目录](docs/COMPOSE.md#项目目录与配置另存)支持浏览 DSM 共享文件夹、[授权项目子目录](docs/SHARES.md#在网页选择项目目录)、读取已有主文件、预览相对挂载、配置另存、自定义容器名和数字 UID/GID。
- [镜像仓库](docs/USER_GUIDE.md)可搜索 Docker Hub、Quay.io 公开镜像，选中后点击「下载」选择或输入标签，也可按摘要或短名拉取。在本地镜像列表查看进度、展开日志、取消或重试。拉取完成后可直接创建容器并选择镜像声明的 TCP 端口。
- [私有仓库登录](docs/USER_GUIDE.md#私有仓库登录)支持凭据更新、退出和按完整地址拉取，原生 Compose 部署时复用登录。支持[浏览私有目录和查询标签](docs/USER_GUIDE.md#浏览私有仓库和查询标签)，可按标签或摘要拉取。
- [仓库 CA 证书](docs/USER_GUIDE.md#仓库-ca-证书)支持分站点导入、指纹核对、连接测试和证书轮换，不修改系统信任库。
- [容器运行时代理](docs/PROXY.md#容器运行时代理)可按容器、Pod 成员或 Compose 服务设置代理地址和 NO_PROXY。
- [镜像拉取代理](docs/PROXY.md) 支持 HTTP、HTTPS、SOCKS5 和 SOCKS5h，可按项目和仓库匹配、测试和切换备用连接。
- 通过「容器 → 编辑配置」[预览变更并重建](docs/USER_GUIDE.md)，支持独立容器和 Pod 成员。代理设置在「镜像 → 拉取镜像」按钮旁。
- 新建容器支持内存限制、CPU 权重、TCP 端口、命名卷、环境变量和启动参数。
- 从项目或容器列表打开详情，查看 CPU、内存趋势和应用日志。侧栏「日志」提供可搜索的操作记录。
- 在[网络](docs/USER_GUIDE.md#网络)创建 IPv4 或双栈网桥，批量连接已有容器。支持独立 CLI。
- 管理界面使用简体中文，浅色、深色和跟随系统三种外观。
- [NAS 共享文件夹](docs/SHARES.md) 支持按目录授权、只读挂载和明确允许的读写挂载。
- [原生 Pod](docs/KERNEL.md) 支持共享网络、发布端口、加入成员、启停和空组删除。
- [只读 MCP](docs/MCP.md) 支持限时授权、查询汇总和即时撤销。
- [Compose 项目](docs/COMPOSE.md) 支持多文件编辑、校验、部署、启停、日志和版本回退。容器也支持 CPU 绑核。
- [透明代理](docs/PROXY.md#透明代理)可为独立容器和 Compose 服务转发 IPv4 TCP。

Docker 数据迁移、内置 AI、MCP 写操作、备份、自动更新和其他机型仍在开发计划中。功能边界见[需求清单](docs/REQUIREMENTS.md)。

## 开发

在 Linux x86_64 上准备 rootless Podman、Go、Node.js、npm 和 ImageMagick。

```sh
go test -race ./...
./build.sh
./tests/package.sh
```

构建输出保存在 `dist/`，不纳入 Git。更多内容见 [构建说明](docs/BUILD.md) 和 [测试清单](docs/TESTING.md)。

MoeTwT · 开发协作 OpenAI Codex · [AGPL-3.0](LICENSE) · [第三方组件](docs/THIRD_PARTY.md)
