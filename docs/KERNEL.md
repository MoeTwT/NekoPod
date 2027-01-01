# DSM 内核与 Pod 兼容性

实测环境为 RR 引导的 DSM 7.3.2，模拟 SA6400（epyc7002），运行 Linux 5.10.55+。DSM 报告的型号不能代表物理硬件。当前没有原厂 SA6400 的验证结果。

## 原生 Pod

Podman 5.8.11 在创建共享父 cgroup 时会尝试创建 pids 控制组。在此环境中，内核没有注册该控制器。单独把容器的 pids_limit 设为 0 无法解决父组创建失败。不要改写或重新挂载系统的 cgroup 文件系统。

NekoPod 0.3.2 创建 Pod 时保留基础容器并使用 `--share-parent=false`。在此版本的 [Podman 命令实现](https://github.com/containers/podman/blob/v5.8.11/cmd/podman/pods/create.go#L148-L185)中，关闭基础容器会跳过 ShareParent 赋值。保留基础容器后，成员共享网络、IPC 和主机名，内存及 CPU 权重按成员设置。端口在创建 Pod 时发布，成员间可以使用回环地址访问。

只有带 NekoPod 管理标记和基础容器的 Pod 可在界面加入成员或执行管理操作。移除 Pod 前先删除成员容器。请先备份所需的可写层数据。一次性任务正常退出后，若其他成员仍在运行，Podman 可能显示 Degraded，请结合各成员退出码判断。

## 三项独立的宿主能力

| 能力 | 运行中检查 | 内核选项 |
|---|---|---|
| 系统调用过滤 | /proc/self/status 的 Seccomp 字段及过滤器支持 | CONFIG_SECCOMP、CONFIG_SECCOMP_FILTER |
| 任务数上限 | /proc/cgroups 中的 pids 以及控制器挂载 | CONFIG_CGROUP_PIDS |
| CPU 时间硬配额 | cgroup v1 CPU 控制器中的 cpu.cfs_quota_us | CONFIG_CFS_BANDWIDTH |

[RR 的 7.3 基础配置](https://github.com/RROrg/dsm_linux/blob/epyc7002-7.3-5.10.55/synology/synoconfigs/epyc7002)关闭了上述三类功能。运行中的系统也没有提供这些接口。基础配置不能代替实际引导版本的最终配置。[Linux 5.10 调度与控制组配置](https://github.com/torvalds/linux/blob/v5.10/init/Kconfig)和[架构配置](https://github.com/torvalds/linux/blob/v5.10/arch/Kconfig)将它们定义为布尔选项，不能编译为独立可加载模块。AppArmor 和 CPU 权重仍可使用，但不能提供等价功能。

## 原生运行的边界

在测试机上，PR_GET_SECCOMP 返回 EINVAL，seccomp 系统调用查询返回 ENOSYS。安装 libseccomp 或设置容器选项无法添加该系统调用。AppArmor 已强制执行，实测禁止提权标记为 1，绑核后 Cpus_allowed_list 为 0。绑核无法设置半核这样的时间上限。

更换内核需单独验证引导、网卡、存储驱动与第三方模块。对比 [RR 源码](https://github.com/RROrg/dsm_linux/tree/fc9916bbe678400c962146b63e162d02e0dfeaaf) 的两份本地构建，启用上述四项后 task_struct 大小由 7104 变成 7168 字节。这是源码实验，不能据此推断实机二进制兼容。仅版本字符串相同不足以保证模块可以安全复用。请先在独立介质准备可恢复的引导和数据备份，使用空白测试盘验证。套件不会修改宿主引导或内核。
