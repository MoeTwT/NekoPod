import { packageRequest } from "./session";
import { defineStore } from "pinia";
import { ref } from "vue";
export type ProxySettings = {
  Transparent?: boolean;
  Endpoint: string;
  NoProxy: string;
};
export type ShareMount = { Source: string; Target: string; Writable: boolean };
export type Row = {
  Id: string;
  Name: string;
  Owner?: string;
  Service?: string;
  Names?: string[];
  Image?: string;
  ImageID?: string;
  State?: string;
  Status?: string;
  Driver?: string;
  PodName?: string;
  Managed?: boolean;
  Members?: number;
  Size?: number;
  Containers?: number;
  Subnets?: { Subnet: string; Gateway?: string }[];
  Networks?: string[];
  Ports?: {
    host_ip: string;
    host_port: number;
    container_port: number;
    protocol?: string;
  }[];
};
export type Page = "Containers" | "Images" | "Volumes" | "Networks" | "Pods";
type Snapshot = Record<Page, Row[]> & {
  Compose?: boolean;
  ProxyProfiles?: boolean;
  Rebuild?: boolean;
  RegistrySearch?: boolean;
  RegistryAuth?: boolean;
  PrivateCatalog?: boolean;
  RegistryCA?: boolean;
  RegistryPush?: boolean;
  RuntimeProxy?: boolean;
  TransparentProxy?: boolean;
  ContainerDetails?: boolean;
  ProjectDirectory?: boolean;
  FolderBrowser?: boolean;
  ShareMounts?: boolean;
  Limits?: { CPUs: string; Quota: boolean; Pids: boolean };
  PodCreation: boolean;
  PodMembers: boolean;
  Info: {
    Version: { Version: string };
    Host: {
      Kernel: string;
      Arch: string;
      CgroupVersion: string;
      NetworkBackend: string;
      MemTotal: number;
      MemFree: number;
      Security: { ApparmorEnabled: boolean; SeccompEnabled: boolean };
    };
    Store: {
      GraphDriverName: string;
      GraphRootAllocated: number;
      GraphRootUsed: number;
    };
  };
};
export function checkAccess(status: number) {
  if (status === 401)
    throw new Error("DSM 会话无效或已过期，请重新登录 DSM 并打开 NekoPod");
  if (status === 403)
    throw new Error("访问被拒绝，请检查 DSM 管理员权限和代理访问规则");
  if (status === 421 && window.location.protocol === "http:")
    throw new Error(
      "HTTP 仅限同网段设备通过 NAS 内网 IP 和 DSM 端口直连。使用域名、代理或跨网段访问时，请改用 HTTPS。",
    );
  if (status === 421)
    throw new Error(
      "仅支持局域网 IP 直连或 HTTPS 域名。公网 IP 不可直连。使用反向代理时请检查可信代理设置。",
    );
}
export async function call(data: object, signal?: AbortSignal) {
  const action = "Action" in data ? data.Action : "";
  const r = await packageRequest(
    action === "folder-grant" || action === "folder-revoke"
      ? "folders"
      : "engine",
    data,
    signal,
  );
  checkAccess(r.status);
  if (r.status === 503)
    throw new Error("引擎服务未连接，请检查管理员初始化和服务状态");
  const res = await r.json().catch(() => null);
  if (!r.ok || res === null)
    throw new Error(res?.error || "请求失败，请检查 DSM 服务");
  return res;
}
export const useEngine = defineStore("engine", () => {
  const data = ref<Snapshot>(),
    error = ref(""),
    loading = ref(false),
    updated = ref("");
  let lastFull = 0;
  async function update(light: boolean) {
    if (loading.value) return;
    loading.value = true;
    try {
      if (light && data.value?.Limits && performance.now() - lastFull < 14500) {
        data.value.Containers = await call({ Action: "activity" });
      } else {
        data.value = await call({ Action: "status" });
        lastFull = performance.now();
      }
      error.value = "";
      updated.value = new Date().toLocaleTimeString();
    } catch (e) {
      data.value = undefined;
      error.value = (e as Error).message;
    } finally {
      loading.value = false;
    }
  }
  return {
    data,
    error,
    loading,
    updated,
    refresh: () => update(false),
    poll: () => update(true),
  };
});
