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

从 0.5.0 起仅运行原生 Podman。升级前请停止旧版额外运行环境并单独备份其数据。项目管理需要 0.5.0 或更新的本机管理服务，[代理配置](PROXY.md) 需要 0.6.0 或更新的服务。仅升级 SPK 不能启用这些新功能。旧版数据不自动转换或删除。

## 停用和移除

先停止所有 NekoPod 容器和套件。确认 `readlink /usr/local/bin/nekopod` 指向安装卷的 @NekoPod 目录，检查 `sudo /usr/local/bin/nekopod ps`。在 root 下执行该**私有目录**中的 `./remove`，然后在套件中心卸载。此步骤移除服务、专用 AppArmor 策略和 CLI 链接，保留引擎目录及数据。单独卸载 SPK 不会自动移除 root 服务。不要删除任何共享挂载或其他套件目录。已加载的模块和部分通用 Netavark 链可能留在内核中。

## 管理入口

0.6.7 起，NekoPod 的管理接口按以下规则接受 DSM 桌面请求。所有浏览器请求仍须通过管理员会话、同源与请求头校验。访问限制由套件 CGI 执行，不改变 DSM 登录页、防火墙或路由器。

| DSM 入口 | 结果 |
|---|---|
| 同网段设备直接访问 NAS 私网 IP 和实际 DSM 端口 | HTTP、HTTPS 均可。HTTP 不加密，仅适用于可信网络 |
| HTTPS 域名 | 可直连或使用下方的可信 HTTPS 反向代理 |
| 公网 IP 直连 | HTTP、HTTPS 均拒绝 |
| HTTP 域名、跨网段私网 IP、经代理访问内网 IP | 拒绝 |

局域网直连按 NAS 接口的实际前缀判断。客户端与服务端需使用私网 IPv4 或 IPv6 ULA，Host 必须匹配服务端地址和端口。存在转发头时不能使用直连例外。不同 VLAN 或 VPN 访问请使用 HTTPS 域名。MCP 和密钥管理始终要求 HTTPS。

**HTTP 会以明文传送会话、配置和输入的凭据。** 共享 Wi-Fi、访客网络或有敏感配置时请使用证书匹配的 HTTPS 域名。勿向公网转发 DSM 的 HTTP 端口。来源检查不能识别所有隐藏来源的转发设备，请在网络边界限制访问。

## HTTPS 反向代理

直接使用 DSM 的 HTTPS 端口不需要额外配置。若反向代理接收 HTTPS 后通过内网 HTTP 转发给 DSM，请在受保护的网络中使用固定的代理来源 IP。代理必须保留 Host，并覆盖来自客户端的 X-Forwarded-Host 和 X-Forwarded-Proto。只有具备可靠对端地址的单级代理可用。请勿把未加密的后端端口暴露到公网。

本机管理员可在 /var/packages/NekoPod/etc/https-proxy.json 中配置一条受信规则。例如下面的 peer 表示 DSM 看到的直接代理地址，host 是浏览器访问的域名，非标准端口需一并填写。请替换示例值。不要填写用户的公网 IP、通配符或网段。

```json
{"peer":"172.19.0.77","host":"nas.example.org"}
```

使用 root 拥有、组为 NekoPod、权限 0640 的普通文件。先在 root 私有目录写入并检查，再安装到目标位置，避免以 root 跟随套件目录内的符号链接。规则每次请求重新读取。若代理容器重建后地址改变，核实新地址再更新规则。删除规则会关闭该代理入口，不影响符合条件的局域网直连。

- 401 表示无法确认 DSM 会话。请从 DSM 桌面图标打开套件，以使用当前会话的防跨站令牌。升级后关闭旧窗口再打开。若仍提示会话无效，请重新登录 DSM。
- 403 表示权限或访问策略拒绝，检查管理员组与上游代理。
- 421 表示来源校验失败，检查浏览器 Origin、实际代理 IP、HTTPS 协议及 Host。不要关闭同源保护。

可信代理仅用于识别 HTTPS 入口。仍需 DSM 管理员会话和同源校验，MCP 仍需独立密钥。此配置只影响 NekoPod，不更改其他套件。

## 同步更新本机管理程序

0.5.0 至 0.6.12 的原生版本使用相同的运行时布局。更新 SPK 后若镜像仓库、容器编辑、代理、共享目录或项目功能缺失，请检查本机管理程序。首次安装请用上面的完整流程。下列步骤仅适用于原生 0.5.0、0.5.1、0.6.0、0.6.1、0.6.2、0.6.3、0.6.4、0.6.5、0.6.6、0.6.7、0.6.8、0.6.9、0.6.10 或 0.6.11 升级到 0.6.12，且引擎运行时、策略和脚本未另行修改。

1. 先备份项目与持久数据。确认没有正在执行的 NekoPod 操作，关闭套件窗口。请从可信发布页 SHA256SUMS 取得与 SPK 配套的 NekoPod-engine.tar.gz 摘要，将它赋给 root 会话中的 EXPECTED。
2. 检查下列命令和路径。只提取经校验的 helper，保留旧文件并重启 NekoPod 管理服务。不会自动迁移引擎和卷。

```sh
(
  set -eu
  umask 077
  test "$(id -u)" = 0
  test "${#EXPECTED}" = 64
  case "$EXPECTED" in *[!a-f0-9]*) exit 1;; esac
  base=$(dirname "$(readlink -f /usr/local/bin/nekopod)")
  echo "$base" | grep -Eq '^/volume[0-9]+/@NekoPod$'
  cd "$base"
  test "$(stat -c '%u:%a' .)" = 0:700
  work=$(mktemp -d .upgrade.XXXXXXXX)
  cp /var/packages/NekoPod/target/share/NekoPod-engine.tar.gz "$work/engine.tar.gz"
  echo "$EXPECTED  $work/engine.tar.gz" | sha256sum -c -
  tar -xzOf "$work/engine.tar.gz" ./helper > "$work/new"
  test -s "$work/new"
  chmod 700 "$work/new"
  cp -p helper "$work/previous"
  echo "Backup $base/$work/previous"
  mv "$work/new" helper
  if ! systemctl restart nekopod-helper; then
    cp -p "$work/previous" "$work/restore"
    mv "$work/restore" helper
    systemctl restart nekopod-helper
    exit 1
  fi
  rm "$work/engine.tar.gz"
)
```

3. 确认服务保持运行，重新打开套件验证。若异常，请先停止操作，使用上述私有目录下的 previous 恢复原程序并重启管理服务。降级到 0.6.8 或更早版本前，先停用透明代理并重建相关容器，备份授权文件并恢复旧版可识别的授权（不含 ProjectOwnerUID），防止代理失效或授权解析失败。升级不会默认开放任何 [NAS 目录](SHARES.md)。
