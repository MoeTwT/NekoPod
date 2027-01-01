import { defineStore } from "pinia";
import { ref } from "vue";
export type Row = {
  Id: string;
  Name: string;
  Names?: string[];
  Image?: string;
  State?: string;
  Status?: string;
  Driver?: string;
  PodName?: string;
  Managed?: boolean;
  Members?: number;
  Size?: number;
  Containers?: number;
  Subnets?: { Subnet: string }[];
  Networks?: string[];
  Ports?: { host_ip: string; host_port: number; container_port: number }[];
};
export type Page = "Containers" | "Images" | "Volumes" | "Networks" | "Pods";
type Snapshot = Record<Page, Row[]> & {
  VM?: {
    Installed: boolean;
    KVM: boolean;
    FailedPorts?: number[];
    Running: boolean;
  };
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
export async function call(data: object) {
  const r = await fetch("./api.cgi", {
    method: "POST",
    cache: "no-store",
    headers: { "Content-Type": "application/json", "X-NekoPod": "1" },
    body: JSON.stringify(data),
  });
  if ([401, 403].includes(r.status))
    throw new Error("请使用 DSM 管理员通过 HTTPS 登录后重新打开");
  if (r.status === 503)
    throw new Error("引擎服务未连接，请检查管理员初始化和服务状态");
  const res = await r.json().catch(() => null);
  if (!r.ok || res === null)
    throw new Error(res?.error || "请求失败，请检查 DSM 服务");
  return res;
}
export const useEngine = defineStore("engine", () => {
  const mode = ref<"native" | "enhanced">("native"),
    data = ref<Snapshot>(),
    error = ref(""),
    loading = ref(false),
    updated = ref("");
  async function refresh() {
    if (loading.value) return;
    loading.value = true;
    try {
      data.value = await call({ Mode: mode.value, Action: "status" });
      error.value = "";
      updated.value = new Date().toLocaleTimeString();
    } catch (e) {
      data.value = undefined;
      error.value = (e as Error).message;
    } finally {
      loading.value = false;
    }
  }
  async function select(next: "native" | "enhanced") {
    if (loading.value || next === mode.value) return;
    mode.value = next;
    data.value = undefined;
    error.value = "";
    updated.value = "";
    await refresh();
  }
  return { data, error, loading, updated, refresh, mode, select };
});
