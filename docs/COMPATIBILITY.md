# 兼容性矩阵

2027-01-01 在 RR 引导的模拟 SA6400、DSM 7.3.2-86009 Update 6、epyc7002、x86_64、Linux 5.10.55+、cgroup v1、Btrfs 上验证。宿主使用 cgroup v1。可选[增强模式](ENHANCED.md)已在独立 Linux 内核中验证 cgroup v2、seccomp、进程数上限及 CPU 硬配额。未验证其他型号、ARM64 或整机重启。下表为原生模式。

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
| 官方套件 | 测试前后官方 Container Manager 运行，Docker API 可达，未操作其容器 |
| 直连与代理 | 本次直连 Docker Hub 超时，经本机 HTTP 和 SOCKS5 代理成功拉取 BusyBox。HTTPS 代理及认证代理未实测 |

[上游支持政策](https://github.com/podman-container-tools/community/blob/main/SUPPORT.md)列出 Podman 5.8 维护至 2027-06-07。Podman 6 移除了 cgroup v1 与 iptables 支持，不可在此机型上直接替换。
