# 验收记录

2027-01-01，预览构建 0.3.0-0002。实机详情见 [兼容性](COMPATIBILITY.md)。

- 使用本机 Podman 构建独立探针，将 dist/probe.tar 传给隔离引擎。导入时指定 ENTRYPOINT 为 ["/probe"]。无网络启动返回 nekopod-ok。以 volume 子命令写入命名卷，再次只读挂载后内容一致。
- 独立网络上的 serve 容器提供 HTTP 8080。NAS 仅回环映射和第二个容器的 get 请求均收到 nekopod-ok。检查实际内存、CPU 权重、AppArmor enforce 状态。拉取代理未自动注入测试容器。
- 通过 DSM 套件工具安装 0001 并升级至 0002，镜像保留。特权服务手动校验并单独更新。用有 TERM 处理的临时容器测试套件停启，状态从 running 变为 exited 再恢复 running。
- Chromium 直接打开真实 DSM HTTPS 下的套件页面。未登录 401，管理员 200。0001 首次测试等待停止超时，0002 放宽测试超时后创建网络、命名卷、拉取镜像、启动、查日志、停止、删除、清理网络和卷均成功。未通过人工 DSM 主菜单点击验收。
- 测试后清除临时镜像、容器、测试卷和网桥。未测试整机重启、完整卸载重装、历史业务迁移、负载耐久、AI 服务或 Compose。测试时禁止调用 Docker 清理命令。

## 0.3.1-0003

在上述 SA6400 升级后，用 Chromium 从 DSM「AI 管理」签发短期测试授权。官方 Go SDK stdio 客户端完成 initialize、tools/list 和 tools/call。仅提供 nekopod_status，得到 Podman 5.8.11 与计数。撤销后在同一进程再调用得到 401。测试授权及本地密钥已清除。未调用任何外部模型。
