# 安装与移除

仅面向[已验证平台](COMPATIBILITY.md)的隔离测试。需要 DSM 管理员权限。初始化会建立独立的 root 服务、AppArmor 配置、私有容器存储、CLI 软链接和必要的内核模块。启动网桥容器时 Netavark 会管理自己的防火墙规则。先备份。不要在主力服务上试用。

1. 从可信源码构建或获取经过验证的 SPK。对照可信渠道给出的 SHA256SUMS 核对 SPK 和引擎包。用「套件中心 → 手动安装」安装并启动。
2. 使用管理员 SSH 会话进入 root。设置 `EXPECTED` 为**本次可信构建输出**中 NekoPod-engine.tar.gz 的 64 位 SHA-256。不要从套件可写目录读取预期值。检查归档中的安装和移除脚本，确认目标系统符合要求。
3. 在 root 下执行以下步骤。首次安装才使用此方法。不要直接以 root 执行低权限套件路径内的脚本。

```sh
(
  set -eu
  umask 077
  test "$(id -u)" = 0
  test "${#EXPECTED}" = 64
  case "$EXPECTED" in *[!a-f0-9]*) exit 1;; esac
  work=$(mktemp -d /tmp/nekopod.XXXXXXXX)
  trap 'rm -rf "$work"' EXIT
  cd "$work"
  cp /var/packages/NekoPod/target/share/NekoPod-engine.tar.gz engine.tar.gz
  echo "$EXPECTED  engine.tar.gz" | sha256sum -c -
  tar --no-same-owner -xzf engine.tar.gz
  chmod 700 "$work"
  sh ./install
)
```

4. 通过 HTTPS 登录 DSM，从主菜单打开 NekoPod。先查看版本和安全提示。使用 `sudo /usr/local/bin/nekopod info` 验证 CLI。管理服务仅开放私有 Unix 套接字。
5. 升级 SPK 会更新桌面应用和 CGI。特权服务保持现有版本。引擎更新必须单独验证、备份及迁移，当前不支持自动引擎升级。已有目录或服务会阻止覆盖安装。

可选安装[增强引擎](ENHANCED.md)。卸载前请先关闭增强引擎并备份其数据盘。

## 停用和移除

先停止所有 NekoPod 容器和套件。确认 `readlink /usr/local/bin/nekopod` 指向安装卷的 @NekoPod 目录，检查 `sudo /usr/local/bin/nekopod ps`。在 root 下执行该**私有目录**中的 `./remove`，然后在套件中心卸载。此步骤移除服务、专用 AppArmor 策略和 CLI 链接，保留引擎目录及数据。单独卸载 SPK 不会自动移除 root 服务。不要删除任何共享挂载或其他套件目录。已加载的模块和部分通用 Netavark 链可能留在内核中。
