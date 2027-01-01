# NekoPod

[简体中文](README.md) · [English](README.en.md)

在群暉 DSM 桌面管理獨立的 Podman 容器。預覽版以 RR 引導的模擬 SA6400、DSM 7.3.2、x86_64 與 cgroup v1 為測試目標。支援映像檔下載、容器建立與啟停、記錄、網路及儲存卷。原生 Pod 支援共用網路和連接埠，資源限制按成員設定。介面目前為簡體中文。

首次安裝需由管理員核對並初始化本機服務。測試機核心缺少 seccomp 和 pids 控制器，請僅使用可信任的映像檔。[唯讀 MCP](docs/MCP.md) 支援限時授權和撤銷。[原生 Compose 專案](docs/COMPOSE.md) 支援多檔編輯、驗證、部署、服務記錄及版本回復。[映像檔下載代理](docs/PROXY.md) 支援依專案和倉庫選擇連線、測試與備援切換。[NAS 共用資料夾](docs/SHARES.md) 支援掛載已授權的目錄。內建 AI 與寫入權限仍在規劃中。請參閱[安裝與移除](docs/INSTALL.md)、[建置方式](docs/BUILD.md)及[測試紀錄](docs/TESTING.md)。

支援[編輯與重建](docs/USER_GUIDE.md)獨立容器及 Pod 成員，可預覽差異，啟動失敗時會嘗試還原。請同步更新 SPK 和本機管理服務。代理設定已移至映像檔下載按鈕及連線選項旁。

[映像檔倉庫](docs/USER_GUIDE.md)可搜尋 Docker Hub 和 Quay.io 公開映像檔，依標籤或摘要下載，查看背景下載狀態及取消任務。將套件與本機管理服務更新至 0.6.4 或以上，即可登入私人 HTTPS 倉庫，透過完整位址下載映像檔。原生 Compose 會沿用主機名稱與連接埠相符的登入資訊。搜尋仍僅限公開倉庫。
