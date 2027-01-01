# NekoPod

[简体中文](README.md) · [English](README.en.md)

在群暉 DSM 桌面管理獨立的 Podman 容器。預覽版以 RR 引導的模擬 SA6400、DSM 7.3.2、x86_64 與 cgroup v1 為測試目標。支援映像檔下載、容器建立與啟停、記錄、網路及儲存卷。原生 Pod 支援共用網路和連接埠，資源限制按成員設定。介面目前為簡體中文。

[增強模式](docs/ENHANCED.md)以獨立 KVM 虛擬機執行 Podman 6.2.1，支援 seccomp、CPU 硬配額和行程數上限。預設保留原生模式。

首次安裝需由管理員核對並初始化本機服務。測試機核心缺少 seccomp 和 pids 控制器，請僅使用可信任的映像檔。[唯讀 MCP](docs/MCP.md) 支援限時授權和撤銷。Compose、內建 AI 與寫入權限仍在規劃中。請參閱[安裝與移除](docs/INSTALL.md)、[建置方式](docs/BUILD.md)及[測試紀錄](docs/TESTING.md)。
