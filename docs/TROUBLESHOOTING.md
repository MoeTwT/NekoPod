# 故障排查

- 401 或 403：检查 HTTPS、DSM 管理员会话和反向代理是否保留 Origin 与 Host。
- 503：检查 `sudo systemctl status nekopod-helper`、套件运行状态和管理员初始化步骤。
- 拉取失败：检查完整仓库名称、代理协议、端口、证书和认证。不要关闭 TLS 校验。
- 网桥失败：检查网段冲突、iptables 版本、xt_comment 以及私有 xtables 目录。不要清空 NAS 防火墙。
- Pod 创建不可用：查看 /proc/cgroups 的 pids 支持情况。不要针对单个套件修改系统内核。
