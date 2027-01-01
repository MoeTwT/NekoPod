# NekoPod

[简体中文](README.md) · [繁體中文](README.zh-TW.md)

An independent Podman manager for Synology DSM. This early preview was tested on an RR system emulating the SA6400 running DSM 7.3.2 on x86_64 with cgroup v1. It includes a DSM desktop application, an administrator-authenticated CGI and a separately initialized local service. The interface currently uses Simplified Chinese.

[Enhanced mode](docs/ENHANCED.md) runs Podman 6.2.1 in a separate KVM guest with seccomp, cgroup v2, CPU quotas, process limits and persistent storage. The native engine remains the default.

Test only with trusted images. This kernel lacks seccomp and the pids controller. Native Pods use an infra container and per-member cgroups. Network and ports are shared. [Read-only MCP](docs/MCP.md) exposes aggregate status through expiring credentials. Compose, built-in AI and MCP write access remain planned. Build with `./build.sh`, verify with `./tests/package.sh`, then follow the [installation instructions](docs/INSTALL.md). The privileged helper has its own removal procedure.

AGPL-3.0 · MoeTwT, with OpenAI Codex.
