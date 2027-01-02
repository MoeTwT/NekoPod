# Compose 项目

「项目」直接调用同一台 NAS 上的 NekoPod 原生 Podman。使用 compose-go 解析文件，在服务端将受支持的字段转换成逐项验证的 Podman 参数。无需安装 Docker、外部 Compose 命令或向网络开放引擎接口。旧版只更新 SPK 后还需要更新本机管理服务。

## 从草稿到运行

1. 点击「项目 → 新建项目」，输入项目名。名称为 1–32 位小写字母、数字、短横线或下划线，首字符为字母或数字。
2. 编写或从电脑导入 compose.yaml。可在另两个标签分别导入 compose.override.yaml 和 .env，文件合计最多 128 KiB。可导出当前文件。编辑器支持全屏和 YAML 字段补全。
3. 「保存草稿」不影响现有服务。草稿允许暂时存在格式错误。再次编辑可对比已部署版本，其他管理员修改后会拒绝旧版本写入。
4. 「校验配置」显示启动次序、镜像、端口、卷挂载点。省略宿主 IP 会对所有 IPv4 地址发布，建议优先写 127.0.0.1。确认镜像来源和数据备份，再点击「确认部署」。可按项目或仓库自动匹配[拉取代理](PROXY.md)，也可为本次部署选择代理或直连。默认只拉取缺失的镜像。
5. 部署时先检查镜像与已知资源冲突，再重建项目容器。后台任务在关闭窗口后继续，返回项目页可看进度。任务超时为 15 分钟。项目内可查看服务日志、启动、停止、重启、重新部署和回退。

例如在 NAS 回环地址发布一个网页服务，另一个服务通过项目内 DNS 访问它。

```yaml
services:
  site:
    image: busybox:1.37.0
    command: [sh, -c, "echo hello >/data/index.html && exec httpd -f -p 8080 -h /data"]
    ports: ["127.0.0.1:38080:8080"]
    volumes: [content:/data]
  reader:
    image: busybox:1.37.0
    depends_on: [site]
    command: [sh, -c, "while true; do wget -qO- http://site:8080/; sleep 60; done"]
volumes:
  content:
```

## 项目与服务的运行时代理

0.6.8 起，在项目编辑器展开「项目运行时代理」配置[地址与绕过列表](PROXY.md#容器运行时代理)。校验后逐项核对，再部署。下例中 web 继承项目设置，worker 使用独立地址和绕过列表，db 跳过注入。

```yaml
services:
  web:
    image: nginx:alpine
  worker:
    image: busybox:1.37.0
    command: ["sleep", "600"]
    x-nekopod-proxy:
      url: "http://proxy.example.org:7890"
      no_proxy: "localhost,web,db"
  db:
    image: redis:alpine
    x-nekopod-proxy: false
```

服务级映射整体替换项目默认值，必须提供 url，省略 no_proxy 表示空列表。使用布尔值 false 可保留该服务自行设置的环境变量。不要重复定义手动代理变量。

项目默认设置随内部草稿和部署版本保存，回退时随版本恢复。下载文件和「另存到项目目录」只输出文件原文。需要在其他 NekoPod 项目复用时，请在 YAML 明确写出服务级配置。其他 Compose 工具可能忽略这个扩展。

## 项目目录与配置另存

0.6.7 起，先按[共享目录授权](SHARES.md)准备项目专用目录和挂载的其他共享目录。项目名右侧的「项目目录（.）」可选择已授权的目录。保留未指定时仍可使用命名卷和已授权的绝对路径。

例如选择已授权读写的 `/volume1/Apps/Player`，事先创建其 `data` 子目录，另对 `/volume1/Albums` 授予只读权限。请根据实际目录权限选择服务用户。

```yaml
services:
  player:
    image: deluan/navidrome:latest
    container_name: player
    ports: ["4533:4533"]
    restart: unless-stopped
    volumes:
      - "./data:/data"
      - "/volume1/Albums:/music:ro"
```

- `./data` 解析到所选目录内的 data。支持 `.` 绑定整个目录，这会让容器看到配置文件，建议只挂载所需的子目录。禁止上级路径、隐藏目录、符号链接和子挂载点。仅支持已有目录，父级需由 root 持有且组与其他用户不可写。
- 校验面板显示解析后的路径和权限。改变项目目录不会迁移数据。目录选择跟随草稿、部署和回退版本。自定义容器名在项目内必须唯一，不能接管其他容器。可用 `user: "1001:100"` 指定数字 UID 和 GID，请根据实际权限调整，不会自动改属主。
- 「保存草稿」保留内部版本。选择授权读写且受保护的目录后可用「另存到项目目录」明确保存副本。确认后先保存草稿，再以 0600 权限新建 compose.yaml 和非空的 compose.override.yaml、.env。任一同名文件已存在时拒绝写入。副本可能包含明文变量，不自动同步、导入或删除。

## 数据边界

- 项目元数据写入引擎私有目录 data/projects，目录权限 0700，文件 0600。草稿、当前和上一版文件包含明文变量，有管理权限的用户可以读取。列表不返回文件内容。镜像拉取代理配置由本机管理服务独立保存，单次选择不写入项目。避免在配置中写入敏感凭据。
- 项目使用独立网桥、随机所有权标记、命名卷和服务别名。重建会移除容器可写层。持久数据请使用命名卷或授权的 NAS 目录。服务按依赖顺序启动，反序停止。启动成功不保证应用就绪。创建或启动报错时尝试恢复原部署，应用稍后退出不会触发回退。手动回退需要旧镜像仍在本地，会覆盖当前草稿。两种恢复都不会还原卷内数据。
- 「停止」保留容器。「清理」移除容器、网络和部署记录，保留草稿与命名卷。「删除项目」还会移除项目文件，同名新项目不自动认领遗留卷。「彻底删除」同时移除项目所属的命名卷，不强制删除占用中的卷。三项移除操作均需输入项目名确认。
- 仅运行可信镜像。每个服务使用禁止提权设置。镜像声明的匿名卷不会自动创建。手工更改 CLI 资源、断电或存储故障可能造成实际状态与部署记录不一致。操作前应另行备份。

## 当前支持范围

支持 1–16 个服务、镜像、command、entrypoint、environment、x-nekopod-proxy、.env 插值、仅 service_started 的 depends_on、restart、read_only、mem_limit、cpu_shares、cpuset，以及每服务最多 16 个固定 TCP 或 UDP 映射（宿主端口 1024–65535）。命名卷目标限 /data、/mnt、/opt、/config、/app、/srv、/music、/media、/var/lib 及其安全子路径。项目名以界面输入为准。

支持[管理员授权的现有 NAS 目录](SHARES.md)，与命名卷共用目标路径限制。暂不支持 build、设备、特权、任意宿主路径、外部资源、自定义网络、env_file、include、extends、服务健康依赖、Git 或 URL 导入。仅在检测到对应 cgroup v1 控制器时允许 cpus 和 pids_limit，当前测试 NAS 无此能力。绑核只限制可使用的逻辑 CPU，权重只影响竞争时的分配。

校验会检查项目内端口、已有引擎容器及本机 IPv4 套接字占用，部署前再次检查。不会开启监听或一直占用端口。实际启动时仍可能发生竞争，其他程序仅通过 NAT 配置的转发规则也可能无法提前识别。
