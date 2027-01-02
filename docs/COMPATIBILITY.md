# 兼容性矩阵

2027-01-01 在 RR 引导的模拟 SA6400、DSM 7.3.2-86009 Update 6、epyc7002、x86_64、Linux 5.10.55+、cgroup v1、Btrfs 上验证。未验证其他型号、ARM64、cgroup v2 或整机重启。

| 项目 | 结果 |
|---|---|
| Podman 5.8.11 / crun 1.28 / conmon 2.2.1 | 容器运行通过，独立存储 |
| OverlayFS | Btrfs 原生可用 |
| AppArmor | DSM 解析器加载引擎默认配置失败，专用 nekopod-container-v1 强制策略已验证 |
| seccomp | 内核未提供，启动时明确提示，不宜运行不可信镜像 |
| 网络 | Netavark 1.17.2、Aardvark DNS 1.17.1，独立桥接、名称解析和本机端口映射通过 |
| iptables 1.8.3 | 私有 comment 和 mark 扩展，保留参数边界；未替换系统二进制 |
| 资源 | 实测 67108864 字节内存与 512 CPU shares，缺少 CPU CFS 硬配额和 pids 控制器 |
| Pod | 0.3.2 保留基础容器，关闭共享父 cgroup，已验证共享网络、端口及成员独立资源限制。见[内核说明](KERNEL.md) |
| 官方套件 | 测试前后官方 Container Manager 运行，Docker API 可达，仅另建和清理了隔离测试项目，未改变原业务容器 |
| [容器运行时代理](PROXY.md#容器运行时代理) | 隔离网桥实测 HTTP、SOCKS5h 和 NO_PROXY，依赖应用对环境变量的支持 |
| 0.6.9 透明代理 | 隔离网络实测 HTTP CONNECT、SOCKS5、绕过、上游失败阻断、重启和直连对照，仅 IPv4 TCP |
| 镜像拉取连接 | 本次直连 Docker Hub 超时，经本机 HTTP 和 SOCKS5 代理成功拉取 BusyBox。HTTPS 代理及认证代理未实测 |

[上游支持政策](https://github.com/podman-container-tools/community/blob/main/SUPPORT.md)列出 Podman 5.8 维护至 2027-06-07。Podman 6 移除了 cgroup v1 与 iptables 支持，不可在此机型上直接替换。

### 0.6.10 项目目录

在上述 DSM 实机只读核对 SMB 共享清单及现有项目授权。网页选择新项目目录需同版本本机管理服务，新增和撤销授权需 HTTPS。SMB 清单格式不同或不可用时可使用本机预设授权。发布后实机验证套件升级、网页目录授权、Navidrome 相对挂载部署与撤销。其他 DSM 机型及 ACL 组合尚未验证，参见[验收记录](TESTING.md)。

### 0.6.11 传输进度

DSM 上的独立测试程序调用原生 Podman 5.8.11 实测拉取、单层字节进度、镜像 ID 与 TCP 端口识别。需要引擎提供进度数据。无可用伪终端时保留阶段日志，不保证有字节数。

### 0.6.12 双栈网桥与统计

本地 Linux 下使用隔离存储、Podman 5.8.11 与 Netavark，验证两个容器加入同一个附加网桥后通过 IPv4、IPv6 建立连接。此结果不覆盖 DSM 的 IPv6 内核、防火墙或外部连通性。透明代理仍仅支持 IPv4 TCP，禁止添加附加网络。项目资源列、操作日志、双栈及网络成员管理需要同步更新本机管理服务。

### 0.6.13 镜像下载

标签选择和行内下载进度使用现有仓库与传输接口。0.6.13 管理服务可汇总已报告大小的镜像层。0.6.11 和 0.6.12 服务只显示当前层，更早的服务可能只有任务状态。缺少完整操作历史接口时，日志页读取可用的最近项目和镜像任务。本轮 Docker Hub 下载已在本机 Linux 验证，DSM 待实测。
