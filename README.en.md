# NekoPod

[简体中文](README.md) · [繁體中文](README.zh-TW.md)

An independent Podman manager for Synology DSM. This early preview was tested on an RR system emulating the SA6400 running DSM 7.3.2 on x86_64 with cgroup v1. It includes a DSM desktop application, an administrator-authenticated CGI and a separately initialized local service. The interface currently uses Simplified Chinese.

Test only with trusted images. This kernel lacks seccomp and the pids controller. Native Pods use an infra container and per-member cgroups. Network and ports are shared. [Read-only MCP](docs/MCP.md) exposes aggregate status through expiring credentials. [Native Compose projects](docs/COMPOSE.md) support YAML editing, validation, deployment, service logs and rollback. [Image pull proxies](docs/PROXY.md) support project and registry rules, connection tests and one fallback proxy. [NAS bind mounts](docs/SHARES.md) require administrator-approved directories. Built-in AI and MCP write access remain planned. Build with `./build.sh`, verify with `./tests/package.sh`, then follow the [installation instructions](docs/INSTALL.md). The privileged helper has its own removal procedure.

AGPL-3.0 · MoeTwT, with OpenAI Codex.

[Edit and recreate](docs/USER_GUIDE.md) supported standalone containers and Pod members with a change preview and automatic recovery on startup failure. Update both the SPK and the local helper. Open proxy settings next to the image pull button or the connection selector.

[Image registry search](docs/USER_GUIDE.md) covers public Docker Hub and Quay.io repositories. Select a repository and click Download, then choose or type a tag. You can also pin a digest. The local image row shows progress across layers with known sizes. Click the progress to read the log. Successful downloads leave only the image row. For private HTTPS registries, update both the SPK and local helper to 0.6.4 or later. Sign in under Images and pull by full image reference. Native Compose pulls use the same saved login for the exact host and port. With both components at 0.6.5 or later, browse an authenticated registry and pull by tag or digest. If catalog access is restricted, enter a repository path to list tags directly. Keyword search remains public.

Version 0.6.6 adds [custom registry CAs](docs/USER_GUIDE.md#仓库-ca-证书). Update both components and open Images → Registry login → CA certificates. Verify the PEM certificates and fingerprints before saving. Trust is selected per registry host and port for sign-in, browsing and pulls, including Compose. DSM's trust store is unchanged.

Version 0.6.7 adds [image push](docs/USER_GUIDE.md#推送本地镜像), [Compose project directories](docs/COMPOSE.md#项目目录与配置另存), relative mounts, custom container names and numeric users. Update the SPK and local helper. DSM admins can use a direct same-subnet private IP or an HTTPS domain. HTTP is unencrypted. Public IP literals and HTTP domains are blocked. MCP requires HTTPS.

Version 0.6.10 lets DSM administrators browse visible local shares and authorize a Compose subfolder over HTTPS. You can read an existing Compose file from an authorized NAS directory, preview resolved mounts, show container details and find containers by image. Optional transparent proxying covers IPv4 TCP on individual containers and Compose services. Update both the SPK and local helper.

Version 0.6.8 adds [runtime proxy settings](docs/PROXY.md#容器运行时代理) for containers, Pod members and Compose services. Update both the SPK and the local helper. Apps must support proxy environment variables. Credentials are excluded and existing containers require a rebuild to apply changes.

Version 0.6.12 adds project tabs, a dedicated operation log, and container details with resource charts and searchable logs. Create an IPv4 or dual-stack bridge and attach multiple containers from Networks. Additional connections do not survive Compose redeployment. Update both the SPK and helper. Dual-stack connectivity was tested on local Linux and still needs DSM verification.
