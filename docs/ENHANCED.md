# 原生模式和增强模式

在 NekoPod 顶部切换视图。每次打开默认显示原生模式。首次使用增强模式，选择「增强模式 → 启动增强引擎」。切换视图不启动、不停止、不迁移容器。两个引擎可以同时运行，分别存放镜像、容器、网络和命名卷。主机 TCP 端口仍然共用。

| | 原生模式 | 增强模式 |
|---|---|---|
| 系统 | 已有 DSM 内核 | KVM、QEMU 11.1.4、Alpine Linux 3.25、Linux 7.3.11-0-virt |
| 引擎 | Podman 5.8.11、cgroup v1 | Podman 6.2.1、cgroup v2、nftables |
| 资源 | 内存限制、CPU 权重 | 另有 CPU 硬配额和进程数限制 |
| 安全 | 实测环境使用 AppArmor，缺少 seccomp | 独立内核和 seccomp 过滤，未共享宿主目录 |
| 数据 | 套件所在卷的私有引擎目录 | 独立 8 GiB 稀疏磁盘，包含镜像和命名卷 |
| 管理 | DSM、CLI、只读 MCP | DSM 管理界面 |

当前版本固定分配 2 个虚拟 CPU 和 1 GiB 内存。磁盘按需占用空间，需给宿主和虚拟机留出足够的可用空间。磁盘大小不代表备份容量。仅在已启用 KVM 的 x86_64 机器上验证。未提供软件模拟回退，不修改 DSM 引导或内核。

## 使用

- 在「创建容器 → 资源、挂载与启动参数」中，CPU 上限填 500 代表半核，1000 代表一核，0 使用引擎默认值。进程数填 0 使用默认上限 512。CPU 权重决定竞争时的相对份额。
- 默认只将 TCP 端口发布到 NAS 回环。取消「仅允许 NAS 本机访问」会监听所有 IPv4 地址，请先检查防火墙。增强引擎运行期间，已发布的端口保留至删除对应容器或 Pod。已有占用导致重启恢复失败时，页面提示端口号。
- 增强模式通过用户态 NAT 出网。镜像拉取代理中的 127.0.0.1 指虚拟机自身，使用 NAS 本机代理可填 10.0.2.2 和实际端口。默认地址按钮会按当前模式选择。NAT 允许访问本机及局域网服务，请继续使用可信镜像。
- 「概览 → 关闭增强引擎」会记录运行中的成员，停止它们并关闭虚拟机。再次启动时恢复，之前已停止的容器保持停止。套件停启会恢复此前开启的增强引擎。未验证主机断电、异常退出或整机重启。
- 控制通道使用 virtio 串口。宿主通过私有 Unix 套接字配置 QEMU 端口映射，不提供远程 Podman、QMP 或 SSH 管理端口。增强引擎不使用原生的 MCP 授权。

## 安装可选组件

先完成[原生引擎初始化](INSTALL.md)。需要配套的 SPK、本机特权服务和增强引擎包。0.4.1 与 0.4.2 仅更新套件前端和 CGI，可继续使用 0.4.0 的特权服务与增强包。旧版用户升级 SPK 后仍要单独校验并更新特权服务。以下步骤只适合已经运行本版本特权服务且首次安装增强组件的环境。已安装增强组件时拒绝覆盖。

以管理员身份进入 root 会话，将 ARCHIVE 设置为可信构建中增强引擎压缩包的绝对路径，EXPECTED 设置为通过独立可信渠道获取的该包 SHA-256。在受保护的目录中校验复制后的文件。先核对安装路径、目标文件以及可用空间。

```sh
(
  set -eu
  umask 077
  test "$(id -u)" = 0
  test "${#EXPECTED}" = 64
  case "$EXPECTED" in *[!a-f0-9]*) exit 1;; esac
  base=$(dirname "$(readlink -f /usr/local/bin/nekopod)")
  echo "$base" | grep -Eq '^/volume[0-9]+/@NekoPod$'
  test "$(stat -c '%u:%a' "$base")" = 0:700
  test -c /dev/kvm
  test ! -e "$base/enhanced" && test ! -L "$base/enhanced" || exit 1
  work=$(mktemp -d "$base/.enhanced.XXXXXXXX")
  trap 'rm -rf "$work"' EXIT
  cd "$work"
  cp "$ARCHIVE" bundle.tgz
  echo "$EXPECTED  bundle.tgz" | sha256sum -c -
  mkdir runtime
  tar --no-same-owner -xzf bundle.tgz -C runtime
  test -x runtime/bin/qemu-system-x86_64
  test -s runtime/linux && test -s runtime/initrd.gz || exit 1
  chmod 700 runtime
  mv runtime "$base/enhanced"
)
```

## 数据保护

增强引擎关闭且虚拟机已退出后，备份私有目录内的 data/enhanced.raw 和存在的 data/enhanced-ports.json。只迁移其中一项可能导致映射失效。不要在线复制运行中的磁盘，不要手工格式化已有磁盘。镜像、命名卷、数据盘和端口配置不会随切换视图或停止套件而删除。卸载前先在概览关闭增强引擎，再按套件移除步骤操作。

遇到启动错误，检查 KVM、内存和存储空间，管理员可在私有目录查看 data/enhanced-boot.log 或管理服务日志。日志可能含有资源名称，公开前请脱敏。
