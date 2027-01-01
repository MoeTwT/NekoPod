# 第三方组件

- [podman-static v5.8.11](https://github.com/mgoltzsche/podman-static/releases/tag/v5.8.11) 提供静态二进制，[对应构建源](https://github.com/mgoltzsche/podman-static/tree/v5.8.11)。校验值见 build/runtime.sh。该发行版来自第三方。组件保留各自的许可证，包括 Podman、crun、runc、conmon、Netavark、Aardvark DNS、catatonit、pasta 与 fuse-overlayfs。
- [iptables 1.8.3](https://www.netfilter.org/projects/iptables/files/iptables-1.8.3.tar.bz2) 提供 libxt_comment 和 libxt_mark 源码。构建脚本、编译参数与 SHA-256 见 build/xtables.sh，COPYING 随引擎归档提供。
- 前端版本和许可标识见 web/package-lock.json。应用自有代码按 AGPL-3.0 发布。公开分发完整二进制包前还需完成依赖对应源代码、许可文本与 SBOM 核对。
- [compose-go](https://github.com/compose-spec/compose-go) v2.18.0、distribution/reference、go.yaml.in/yaml/v4 及传递依赖见 go.mod 和 go.sum。项目编辑器使用 CodeMirror 和本地打包的 YAML、补全、比较扩展。
