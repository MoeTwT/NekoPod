# 第三方组件

- [podman-static v5.8.11](https://github.com/mgoltzsche/podman-static/releases/tag/v5.8.11) 提供静态二进制，[对应构建源](https://github.com/mgoltzsche/podman-static/tree/v5.8.11)。校验值见 build/runtime.sh。该发行版来自第三方。组件保留各自的许可证，包括 Podman、crun、runc、conmon、Netavark、Aardvark DNS、catatonit、pasta 与 fuse-overlayfs。
- [iptables 1.8.3](https://www.netfilter.org/projects/iptables/files/iptables-1.8.3.tar.bz2) 提供 libxt_comment 和 libxt_mark 源码。构建脚本、编译参数与 SHA-256 见 build/xtables.sh，COPYING 随引擎归档提供。
- 前端版本和许可标识见 web/package-lock.json。应用自有代码按 AGPL-3.0 发布。预发布同时附带第三方许可文本、依赖源码和组件清单。
- [compose-go](https://github.com/compose-spec/compose-go) v2.18.0、distribution/reference、go.yaml.in/yaml/v4 及传递依赖见 go.mod 和 go.sum。项目编辑器使用 CodeMirror 和本地打包的 YAML、补全、比较扩展。

发布构建根据 [源归档锁定清单](../build/runtime-sources.lock) 下载并校验运行时组件、构建配方、crun 的 libocispec 与 OCI 规范子模块、iptables 源码及许可。NekoPod-dependencies.tar.gz 包含这些归档及两个 Go 模块的 vendor 源码。NekoPod 自身源代码和完整构建定义见同一标签。前端使用 npm ci 和 package-lock.json 的完整性校验。THIRD-PARTY-NOTICES.txt 汇集项目、运行时、Go 及前端生产依赖的许可或声明。

NekoPod.cdx.json 按 CycloneDX 1.5 列出已锁定的运行时项目、Go vendor 模块与前端生产依赖。清单按构建输入生成。上游静态二进制的系统库及全部传递依赖没有经过逐项二进制鉴定，组件清单不保证穷尽其中每一个静态链接库。
