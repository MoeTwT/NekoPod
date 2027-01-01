# 架构

DSM AppWindow 通过独立 iframe 加载 Vue 3 页面。页面将带有同源标记的 HTTPS POST 发给套件用户下的 Go CGI。CGI 调用 DSM authenticate.cgi 验证用户并检查 administrators 组。低权限 CGI 只向本地 control.sock 的固定路径转发请求。

root 服务由管理员单独安装，仅向套件组开放 Unix socket。操作经过请求大小、字段、资源 ID、端口、挂载与代理校验。使用独立参数调用 Podman，不执行用户输入的 Shell。命令行仅供本地管理员。容器网桥使用独立私网段，避免与已知路由冲突。宿主机临时代理按拉取进程注入。

引擎目录归 root，放在套件安装卷的 @NekoPod 下，状态位于 data 子目录，临时运行信息位于 /run/nekopod。Podman 使用 SQLite 保存元数据。当前管理服务按请求获取状态。包停启时使用独立的本地生命周期入口记录正在运行的容器 ID，恢复时只启动这些 ID。后续将增加任务队列、审计、项目管理与受控 AI 工具。
