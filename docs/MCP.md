# 只读 MCP 接入

本地 stdio 程序使用官方 Go SDK，通过 DSM 已有的 HTTPS 入口读取 NekoPod 汇总信息。没有有效授权时不允许访问。当前仅提供 `nekopod_status`，不返回容器名称、日志、环境变量、IP 或镜像名称。没有远程 Streamable HTTP 服务和写入工具。

## 建立连接

1. 先通过 HTTPS 登录，再打开 DSM → NekoPod → AI 管理，填写客户端名称并选择有效期。当前可选 1 小时、1 天、7 天或 30 天。每个客户端签发独立的授权。
2. 将只展示一次的密钥保存到使用者专属的本机文件。Unix 权限设置为 0600 或 0400。Windows 请使用当前用户私有的文件夹和 ACL。不要把密钥放进命令参数、配置、聊天或 URL。
3. 在项目根目录执行 `(cd tools/mcp && go build -trimpath -o ../../dist/nekopod-mcp .)`。将本地可执行文件路径与密钥文件路径填入客户端。不同客户端配置格式可能不同。

```json
{
  "mcpServers": {
    "nekopod": {
      "command": "/absolute/path/nekopod-mcp",
      "env": {
        "NEKOPOD_URL": "https://nas.example.org:5001",
        "NEKOPOD_TOKEN_FILE": "/absolute/path/nekopod.key"
      }
    }
  }
}
```

4. 使用与证书匹配的域名。使用私有 CA 时，将通过独立可信渠道核对过的 PEM 公钥证书路径放入 NEKOPOD_CA_FILE。通过 IP 访问私有 CA 设备时，可同时设置 NEKOPOD_TLS_NAME 为证书中的正确 DNS 名。客户端不跟随重定向、不继承 HTTP 代理，也不跳过证书校验。
5. 在客户端调用 `nekopod_status`。撤销或到期后，已有连接下次查询应收到 HTTP 401。更换本地凭据后重启客户端进程。当前上限为 64 条授权，过期条目可手动撤销。

客户端读取凭据文件一次。服务端仅保存摘要和授权元数据，每次请求前后检查授权。卸载前请先撤销所有授权，永久数据目录会保留。后续计划包括按项目授权、诊断、单次写操作审批、完整审计、并发限制及远程传输。
