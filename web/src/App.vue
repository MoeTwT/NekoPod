<script setup lang="ts">
import packageVersion from "../../VERSION?raw";
import PublishedPorts from "./PublishedPorts.vue";
import ImagePorts from "./ImagePorts.vue";
import {
  defineAsyncComponent,
  computed,
  watch,
  ref,
  onMounted,
  onUnmounted,
  nextTick,
} from "vue";
import {
  Activity,
  FolderKanban,
  Box,
  Boxes,
  Layers,
  HardDrive,
  Network,
  LayoutDashboard,
  RefreshCw,
  Plus,
  Search,
  Play,
  Square,
  RotateCw,
  Trash2,
  ScrollText,
  Pause,
  X,
  ArrowDownToLine,
  ArrowUpFromLine,
  Sun,
  Moon,
  Monitor,
  Server,
  ShieldAlert,
  TriangleAlert,
  Bot,
  ArrowUpRight,
  ChevronRight,
  MemoryStick,
  SearchX,
  CheckCircle2,
  Pencil,
} from "@lucide/vue";
import {
  useEngine,
  containerState,
  call,
  type Page,
  type Row,
  type ShareMount,
  type ProxySettings,
} from "./store";
import ShareFolders from "./ShareFolders.vue";
import ContainerDetails from "./ContainerDetails.vue";
import ActivityLog from "./ActivityLog.vue";
import Networks from "./Networks.vue";
import RuntimeProxy from "./RuntimeProxy.vue";
import PullConnection from "./PullConnection.vue";
import ProxyButton from "./ProxyButton.vue";
import Registry from "./Registry.vue";
import RegistryAccounts from "./RegistryAccounts.vue";

import ImagePush from "./ImagePush.vue";
import ImageTransfer, { type Transfer } from "./ImageTransfer.vue";
import Grants from "./Grants.vue";
const Projects = defineAsyncComponent(() => import("./Projects.vue"));
const proxyOpen = ref(false),
  authOpen = ref(false);
const editing = ref(false),
  owner = ref("");
const store = useEngine();
const tabs = [
  ["overview", "概览", LayoutDashboard],
  ["projects", "项目", FolderKanban],
  ["Containers", "容器", Box],
  ["Pods", "Pod", Boxes],
  ["Images", "镜像", Layers],
  ["Networks", "网络", Network],
  ["Volumes", "存储卷", HardDrive],
  ["history", "日志", ScrollText],
  ["mcp", "AI 管理", Bot],
] as const;
const page = ref<"projects" | Page | "overview" | "mcp" | "history">(
    "overview",
  ),
  query = ref(""),
  pending = ref(false),
  issue = ref(""),
  modal = ref(""),
  output = ref(""),
  target = ref(""),
  caption = ref(""),
  toast = ref("");
const main = ref<HTMLElement>();
const stateFilter = ref("");
const podStates: Record<string, string> = {
  Running: "运行中",
  Stopped: "已停止",
  Exited: "已退出",
  Created: "已创建",
  Paused: "已暂停",
};

watch(page, () => {
  stateFilter.value = "";
  main.value?.scrollTo(0, 0);
});
const plaintext = window.location.protocol === "http:";
const projectDetail = ref(false);
const projectsRef = ref<InstanceType<typeof Projects>>();
function navigate(key: typeof page.value) {
  const go = () => {
    detailID.value = "";
    owner.value = "";
    catalog.value = false;
    page.value = key;
    query.value = "";
  };
  if (projectsRef.value && !projectsRef.value.canLeave(go)) return;
  go();
}
const detailID = ref("");
const detailsRow = computed(() =>
  detailID.value
    ? store.data?.Containers?.find((c) => c.Id === detailID.value)
    : undefined,
);
const activePage = computed(() =>
  detailsRow.value ? "Containers" : page.value,
);
const logView = ref<InstanceType<typeof ActivityLog>>();
let savedScroll = 0;
function showDetails(row: Row) {
  savedScroll = main.value?.scrollTop || 0;
  detailID.value = row.Id;
  main.value?.scrollTo(0, 0);
}
function closeDetails() {
  detailID.value = "";
  nextTick(() => main.value?.scrollTo(0, savedScroll));
}
watch(page, () => {
  detailID.value = "";
  projectDetail.value = false;
});
watch(detailsRow, (current, previous) => {
  if (previous && !current && store.data) detailID.value = "";
});
const networkRevision = ref("");
const networkOptions = computed(() =>
  store.data?.Networks?.filter(
    (n) =>
      (!store.data?.NetworkManagement || n.Editable || n.Name === "nekopod") &&
      (!f.value.RuntimeProxy?.Transparent || !n.IPv6Enabled),
  ),
);

const showCaps = ref(false);
const pushSource = ref<Row>();
const catalogProxy = ref("");
const catalog = ref(false),
  transferID = ref(""),
  startingTransfer = ref<Transfer>(),
  transferBusy = ref(false),
  transferring = ref(""),
  dismissedTransfer = ref(""),
  retryingPull = ref(false);
// Older helpers cannot replay a job. Never store a proxy URL on disk.
let legacyPull: { id: string; proxy: string } | undefined;
const browsing = computed(
  () => page.value === "Images" && catalog.value && store.data?.RegistrySearch,
);
const browser = ref<InstanceType<typeof Registry>>();
async function browseSite(host: string, route: string, isPublic = false) {
  catalogProxy.value = route;
  catalog.value = true;
  await nextTick();
  browser.value?.browse(host, isPublic);
}
function localImages() {
  catalog.value = false;
  query.value = "";
  store.refresh();
}
async function startDownload(image: string, proxy = catalogProxy.value) {
  if (transferBusy.value) throw Error("已有镜像正在传输");
  if (proxy === "@") throw Error("请先填写临时代理地址");
  const transfer: Transfer = await call({
    Action: "image-pull",
    Image: image,
    Proxy: proxy,
  });
  legacyPull = store.data?.ImageRetry ? undefined : { id: transfer.ID, proxy };
  await showTransfer(transfer);
}
async function showTransfer(transfer: Transfer) {
  catalog.value = false;
  query.value = "";
  startingTransfer.value = transfer;
  transferStarted(transfer.ID);
  await nextTick();
  startingTransfer.value = undefined;
}
function fromRegistry(image: string, connection?: string) {
  open("pull");
  f.value.Image = image;
  if (connection !== undefined) f.value.Proxy = connection;
}
watch(browsing, (active) => {
  if (!active) catalogProxy.value = "";
});
const theme = ref(localStorage.getItem("np-theme") || "system");
function cycle() {
  theme.value =
    theme.value === "system"
      ? "light"
      : theme.value === "light"
        ? "dark"
        : "system";
  localStorage.setItem("np-theme", theme.value);
}
const empty = () => ({
  Target: "",
  Image: "",
  Memory: 0,
  CPUShares: 0,
  CPUSet: "",
  CPUMilli: 0,
  PidsLimit: 0,
  Network: "nekopod",
  Pod: "",
  Volume: "",
  Shares: [] as ShareMount[],
  Mount: "",
  ReadOnly: false,
  Port: "" as number | "",
  HostPort: "" as number | "",
  Loopback: true,
  Proxy: "",
  RuntimeProxy: undefined as ProxySettings | undefined,
  args: "",
  env: "",
});
const f = ref(empty());
const networkForm = ref({
  Gateway: "",
  IPv6: false,
  IPv6Subnet: "",
  IPv6Gateway: "",
});
// Match Compose's Docker Hub defaults in the confirmation dialog. The helper
// independently validates the final repository, tag and digest before pulling.
const pullImage = computed(() => {
  const value = f.value.Image.trim();
  if (
    modal.value !== "pull" ||
    !value ||
    /\s|:\/\/|@(?!sha256:[a-f0-9]{64}$)/.test(value) ||
    /^[a-f0-9]{64}$/.test(value)
  )
    return "";
  const i = value.indexOf("/");
  const host = value.slice(0, i);
  const qualified = i > 0 && (host === "localhost" || /[.:A-Z]/.test(host));
  const domain = qualified && host !== "index.docker.io" ? host : "docker.io";
  let path = qualified ? value.slice(i + 1) : value;
  if (
    !path ||
    path.endsWith("/") ||
    path.startsWith("/") ||
    path.includes("//")
  )
    return "";
  if (domain === "docker.io" && !path.includes("/")) path = "library/" + path;
  if (!/[:@]/.test(path)) path += ":latest";
  return domain + "/" + path;
});
async function retryPull(image: string, id: string) {
  if (transferBusy.value || retryingPull.value) throw Error("已有镜像正在传输");
  retryingPull.value = true;
  try {
    if (store.data?.ImageRetry) {
      await showTransfer(await call({ Action: "image-pull-retry", Job: id }));
    } else if (legacyPull?.id === id) {
      await startDownload(image, legacyPull.proxy);
    } else {
      throw Error("旧版管理服务无法恢复原连接，请从「拉取镜像」重新指定");
    }
  } finally {
    retryingPull.value = false;
  }
}
function transferStarted(id: string) {
  transferID.value = id;
  main.value?.scrollTo(0, 0);
}
const title = computed(() => tabs.find((t) => t[0] === page.value)?.[1]);
const info = computed(() => store.data?.Info);
const containers = computed(() => store.data?.Containers || []);
const hasPaused = computed(() =>
  containers.value.some((c) => c.State === "paused"),
);
const states = computed(() => [
  ["", "全部"],
  ["running", "运行中"],
  ["stopped", "已停止"],
  ...(hasPaused.value ? [["paused", "已暂停"]] : []),
]);
watch(hasPaused, (present) => {
  if (!present && stateFilter.value === "paused") stateFilter.value = "";
});
const active = computed(
  () => containers.value.filter((c) => c.State === "running").length,
);
const name = (r: Row) => r.Names?.join(", ") || r.Name || r.Id?.slice(0, 12);
const bytes = (n = 0) =>
  n >= 2 ** 30
    ? (n / 2 ** 30).toFixed(1) + " GB"
    : (n / 2 ** 20).toFixed(1) + " MB";
const resourceIcon = computed(() => tabs.find((t) => t[0] === page.value)?.[2]);
const emptyHint = computed(
  () =>
    ({
      overview: "",
      Containers: "拉取镜像后，即可创建第一个容器。",
      Pods: "创建 Pod，让多个容器共享网络和端口。",
      Images: "搜索镜像仓库，或按镜像名拉取。",
      Networks: "为需要互相访问的容器创建独立网络。",
      Volumes: "将需要持久保存的数据挂载到存储卷。",
      projects: "",
      history: "",
      mcp: "",
    })[page.value],
);
const resourceRows = computed(
  () =>
    (page.value === "history" ||
    page.value === "mcp" ||
    page.value === "projects" ||
    page.value === "overview"
      ? []
      : store.data?.[page.value]) || [],
);
const filtered = computed(() => !!query.value.trim() || !!stateFilter.value);
function clearFilters() {
  query.value = "";
  stateFilter.value = "";
}
const rows = computed(() =>
  resourceRows.value.filter(
    (r) =>
      !(
        page.value === "Images" &&
        transferBusy.value &&
        r.Names?.length === 1 &&
        r.Names[0] === transferring.value
      ) &&
      (!stateFilter.value ||
        r.State === stateFilter.value ||
        (stateFilter.value === "stopped" && r.State === "exited")) &&
      [
        name(r),
        r.Id,
        r.Image,
        r.ImageID,
        r.Service,
        r.Status,
        r.PodName,
        r.Networks?.join(" "),
      ]
        .join(" ")
        .toLowerCase()
        .includes(query.value.trim().toLowerCase()),
  ),
);
const label: Record<string, string> = {
  start: "启动",
  stop: "停止",
  pause: "暂停",
  unpause: "恢复",
  restart: "重新启动",
  rm: "删除容器",
  rmi: "删除镜像",
  logs: "容器日志",
  stats: "资源统计",
  pull: "拉取镜像",
  create: "创建容器",
  rebuild: "编辑配置与重建",
  "volume-create": "创建存储卷",
  "volume-rm": "删除存储卷",
  "pod-create": "创建 Pod",
  "pod-start": "启动 Pod",
  "pod-stop": "停止 Pod",
  "pod-rm": "删除 Pod",
  "network-rm": "删除网络",
  "network-create": "创建网络",
};
const add = computed(
  () =>
    ({
      projects: "",
      overview: "",
      Containers: "create",
      Images: browsing.value ? "" : "pull",
      Pods: store.data?.PodMembers ? "pod-create" : "",
      Volumes: "volume-create",
      Networks: "network-create",
      history: "",
      mcp: "",
    })[page.value],
);
const isContainer = computed(() => page.value === "Containers");
const mode = computed(() =>
  [
    "create",
    "rebuild",
    "pull",
    "network-create",
    "pod-create",
    "volume-create",
  ].includes(modal.value),
);
let clock: number, flash: number;
function visible(e: MessageEvent) {
  if (
    e.origin === location.origin &&
    e.source === parent &&
    e.data?.type === "nekopod-visible"
  )
    store.shown = e.data.visible === true;
}
onMounted(() => {
  store.refresh();
  window.addEventListener("message", visible);
  clock = window.setInterval(() => {
    if (
      !document.hidden &&
      store.shown &&
      !pending.value &&
      !editing.value &&
      !proxyOpen.value &&
      !authOpen.value &&
      !pushSource.value &&
      !browsing.value &&
      !modal.value
    ) {
      if (store.data && ["mcp", "history"].includes(page.value)) return;
      if (["overview", "Containers", "projects"].includes(page.value))
        store.poll();
      else store.refresh();
    }
  }, 3000);
});
onUnmounted(() => {
  clearInterval(clock);
  clearTimeout(flash);
  window.removeEventListener("message", visible);
});
type Change = { Field: string; Before: string; After: string };
type Preview = { changes: Change[]; request: object };
const original = ref<{
  Revision: string;
  State: string;
  ArgumentCount: number;
}>();
const preview = ref<Preview>();
const keepCommand = ref(true),
  keepOld = ref(true),
  confirmation = ref("");
const rebuild = computed(() => modal.value === "rebuild");
const creating = computed(() => rebuild.value || modal.value === "create");
const article = ref<HTMLElement>();
const issueBlock = ref<HTMLElement>();
watch(
  issue,
  (message) => {
    if (message) issueBlock.value?.scrollIntoView({ block: "nearest" });
  },
  { flush: "post" },
);
function back() {
  preview.value = undefined;
  confirmation.value = "";
  issue.value = "";
  article.value?.scrollTo(0, 0);
}
async function open(a: string, r?: Row) {
  original.value = undefined;
  back();
  f.value = empty();
  target.value = r
    ? a === "volume-rm" || a === "network-rm"
      ? r.Name
      : r.Id
    : "";
  if (a === "pull" && browsing.value) f.value.Proxy = catalogProxy.value;
  networkRevision.value =
    a === "network-rm" && store.data?.NetworkManagement ? r?.Id || "" : "";
  if (a === "network-create") {
    f.value.Network = "";
    Object.assign(networkForm.value, {
      Gateway: "",
      IPv6: false,
      IPv6Subnet: "",
      IPv6Gateway: "",
    });
  }
  if (r && a === "create") {
    if (page.value === "Pods") f.value.Pod = r.Id;
    else f.value.Image = r.Id;
  }
  caption.value = r && a !== "create" ? name(r) : "";
  modal.value = a;
  output.value = "";
  issue.value = "";
  if (a === "rebuild") {
    pending.value = true;
    try {
      const view = await call({
        Action: "container-config",
        Target: target.value,
      });
      const { Env, Command, Action, ...spec } = view.Spec;
      f.value = { ...empty(), ...spec, env: Env.join("\n") };
      keepCommand.value = view.ArgumentCount > 0;
      keepOld.value = !spec.Pod;
      original.value = view;
    } catch (e) {
      issue.value = (e as Error).message;
    } finally {
      pending.value = false;
    }
  } else if (["logs", "stats", "start", "unpause"].includes(a)) submit();
}
function close() {
  if (!pending.value) {
    modal.value = "";
    preview.value = undefined;
    original.value = undefined;
    f.value = empty();
    issue.value = "";
    output.value = "";
  }
}
async function submit() {
  if (pending.value) return;
  pending.value = true;
  issue.value = "";
  try {
    const { args, env, Pod, ...body } = f.value;
    if (
      creating.value &&
      body.RuntimeProxy?.Transparent &&
      !networkOptions.value?.some((n) => n.Name === body.Network)
    )
      throw Error("透明代理需要 IPv4 网络，请重新选择网络");
    if (modal.value === "pull") {
      if (!pullImage.value)
        throw Error("请填写镜像名，例如 nginx:alpine 或 team/app:latest");
      body.Image = pullImage.value;
    }
    const { CPUMilli, PidsLimit, CPUSet, Shares, ...common } = body;
    const spec = {
      ...common,
      Memory: common.Memory || 0,
      CPUShares: common.CPUShares || 0,
      HostPort: common.HostPort || 0,
      Port: common.Port || 0,
      ...(creating.value && Shares.length ? { Shares } : {}),
      ...(CPUSet ? { CPUSet } : {}),
      ...(store.data?.Limits?.Quota || rebuild.value ? { CPUMilli } : {}),
      ...(store.data?.Limits?.Pids || rebuild.value ? { PidsLimit } : {}),
      ...(creating.value && Pod
        ? { Pod, Network: "", Port: 0, HostPort: 0 }
        : {}),
      ...(common.Network === "none" ? { HostPort: 0, Port: 0 } : {}),
      ...(!common.Volume ? { ReadOnly: false, Mount: "" } : {}),
      Env: env.split("\n").filter(Boolean),
      Command:
        rebuild.value && keepCommand.value
          ? []
          : args.split("\n").filter(Boolean),
    };
    let res;
    if (rebuild.value) {
      if (!original.value) return;
      if (!preview.value) {
        const request = {
          Target: target.value,
          Revision: original.value.Revision,
          Spec: {
            ...spec,
            ...(spec.RuntimeProxy
              ? { RuntimeProxy: { ...spec.RuntimeProxy } }
              : {}),
            ...(spec.Shares
              ? { Shares: spec.Shares.map((row) => ({ ...row })) }
              : {}),
          },
          KeepCommand: keepCommand.value,
        };
        const changes = await call({ ...request, Action: "container-preview" });
        preview.value = { changes, request };
        article.value?.scrollTo(0, 0);
        return;
      }
      if (confirmation.value !== f.value.Target) return;
      res = await call({
        ...preview.value.request,
        Action: "container-rebuild",
        Confirm: confirmation.value,
        KeepOld: keepOld.value,
      });
    } else {
      if (modal.value === "pull" && store.data?.RegistrySearch) {
        await startDownload(spec.Image, spec.Proxy);
        modal.value = "";
        f.value = empty();
        return;
      }
      res = await call({
        Action: modal.value,
        ...(mode.value ? spec : { Target: target.value }),
        ...(modal.value === "network-rm" && networkRevision.value
          ? { Revision: networkRevision.value }
          : {}),
        ...(modal.value === "network-create" && store.data?.NetworkManagement
          ? {
              Gateway: networkForm.value.Gateway,
              IPv6: networkForm.value.IPv6,
              ...(networkForm.value.IPv6
                ? {
                    IPv6Subnet: networkForm.value.IPv6Subnet,
                    IPv6Gateway: networkForm.value.IPv6Gateway,
                  }
                : {}),
            }
          : {}),
      });
    }
    if (modal.value === "logs" || modal.value === "stats") {
      output.value = res || "暂无输出";
      return;
    }
    toast.value = rebuild.value
      ? "重建成功" +
        (res.Backup
          ? " · " + (res.Warning || "已保留原容器") + " " + res.Backup
          : "")
      : label[modal.value] + "成功";
    clearTimeout(flash);
    flash = window.setTimeout(
      () => (toast.value = ""),
      res?.Backup ? 10000 : 3500,
    );
    if (modal.value === "create" && page.value === "Images") {
      page.value = "Containers";
      catalog.value = false;
      clearFilters();
    }
    modal.value = "";
    preview.value = undefined;
    original.value = undefined;
    f.value = empty();
    await store.refresh();
  } catch (e) {
    issue.value = (e as Error).message;
    await nextTick();
    article.value
      ?.querySelector(".error")
      ?.scrollIntoView({ block: "nearest" });
  } finally {
    pending.value = false;
  }
}
</script>
<template>
  <div class="shell" :class="theme" @keydown.esc="close">
    <div id="dialogs"></div>
    <aside class="sidebar">
      <div class="brand">
        <img src="./logo.svg" alt="" /><strong>NekoPod</strong>
      </div>
      <nav aria-label="资源导航">
        <button
          v-for="[key, text, icon] in tabs"
          :key="key"
          :class="{ chosen: key === activePage }"
          :title="text"
          :aria-label="text"
          :aria-current="key === activePage ? 'page' : undefined"
          @click="navigate(key)"
        >
          <component :is="icon" /><span>{{ text }}</span>
          <small
            v-if="
              key !== 'overview' &&
              key !== 'projects' &&
              key !== 'history' &&
              key !== 'mcp' &&
              store.data
            "
            aria-hidden="true"
            class="nav-count"
            >{{ store.data[key]?.length || 0 }}</small
          >
        </button>
      </nav>
      <footer>
        <button @click="cycle" :title="'切换外观 · ' + theme">
          <component
            :is="theme === 'system' ? Monitor : theme === 'light' ? Sun : Moon"
          /><span>{{
            theme === "system"
              ? "跟随系统"
              : theme === "light"
                ? "浅色"
                : "深色"
          }}</span></button
        ><small>v{{ packageVersion.trim().split("-")[0] }} · 预览版</small>
      </footer>
    </aside>
    <main ref="main" :class="{ detail: detailsRow || projectDetail }">
      <header v-show="!detailsRow && !projectDetail">
        <h1>{{ title }}</h1>
        <div
          v-if="page === 'Images' && store.data?.RegistrySearch"
          class="image-switch"
        >
          <button
            :aria-pressed="!catalog"
            :class="{ chosen: !catalog }"
            @click="localImages"
          >
            本地镜像
          </button>
          <button
            :aria-pressed="catalog"
            :class="{ chosen: catalog }"
            @click="catalog = true"
          >
            镜像仓库
          </button>
        </div>
        <div class="grow"></div>
        <small
          class="updated"
          v-if="store.updated && !browsing && page !== 'history'"
          >更新于 {{ store.updated }}</small
        ><button
          v-if="!browsing"
          title="刷新"
          @click="logView ? logView.reload() : store.refresh()"
          :disabled="store.loading"
        >
          <RefreshCw :class="{ spin: store.loading }" /></button
        ><RegistryAccounts
          v-if="page === 'Images' && store.data?.RegistryAuth"
          :proxy="catalogProxy"
          allow-pull
          :allow-browse="store.data.PrivateCatalog"
          @browse="browseSite"
          @changed="browser?.updateHosts($event)"
          @visible="authOpen = $event"
          @pull="fromRegistry"
        />
        <ProxyButton
          v-if="page === 'Images' && !browsing && store.data?.ProxyProfiles"
          @visible="proxyOpen = $event"
        /><button
          v-if="store.data && add"
          class="primary"
          :disabled="add === 'pull' && (transferBusy || retryingPull)"
          @click="open(add)"
        >
          <component :is="add === 'pull' ? ArrowDownToLine : Plus" />{{
            label[add]
          }}
        </button>
        <span id="project-tools" v-if="page === 'projects'"></span>
      </header>
      <div
        v-if="plaintext && page !== 'mcp' && !store.error && store.data"
        class="notice"
      >
        <TriangleAlert />HTTP 连接未加密。输入密码、令牌或敏感配置前，请改用
        HTTPS。
      </div>
      <ImagePush
        v-if="pushSource"
        :source="pushSource"
        @close="pushSource = undefined"
        @started="transferStarted"
      />
      <Registry
        ref="browser"
        v-if="browsing"
        v-model="catalogProxy"
        :transfer-busy="transferBusy"
        :download="startDownload"
      />
      <section class="empty" v-if="page === 'mcp' && plaintext && !store.error">
        <ShieldAlert />
        <h2>请通过 HTTPS 登录 DSM 后再管理 MCP 密钥</h2>
      </section>
      <Grants v-else-if="page === 'mcp' && !store.error" />
      <ActivityLog ref="logView" v-else-if="page === 'history' && store.data" />
      <Networks
        v-else-if="page === 'Networks' && store.data?.NetworkManagement"
        @remove="open('network-rm', $event)"
      />
      <div
        v-else-if="page === 'projects' && (editing || info?.Version?.Version)"
        v-show="!detailsRow"
      >
        <Projects
          ref="projectsRef"
          :hidden="!!detailsRow"
          :owner="owner"
          @editing="editing = $event"
          @container="showDetails"
          @detail="projectDetail = $event"
        />
      </div>
      <section v-else-if="store.error" class="empty">
        <ShieldAlert />
        <h2>{{ store.error }}</h2>
        <button @click="store.refresh">重试</button>
      </section>
      <section v-else-if="!info" class="empty">
        <RefreshCw class="spin" />正在读取引擎状态…
      </section>
      <template v-else>
        <template v-if="!detailsRow">
          <template v-if="page === 'overview'">
            <div class="engine">
              <Server /><b>Podman {{ info.Version.Version }}</b>
              <span class="status running">运行中</span>
              <small v-if="info.Host.Arch"
                >{{ info.Host.Arch }} · Linux {{ info.Host.Kernel }} · cgroup
                {{ info.Host.CgroupVersion }}</small
              >
              <span class="grow"></span>
              <button
                v-if="store.data?.Limits"
                class="cap-toggle"
                :aria-expanded="showCaps"
                aria-controls="kernel-caps"
                @click="showCaps = !showCaps"
              >
                内核能力 <ChevronRight />
              </button>
            </div>
            <div
              id="kernel-caps"
              class="caps"
              v-if="store.data?.Limits"
              v-show="showCaps"
            >
              <dl>
                <div
                  v-for="[key, value] in [
                    [
                      '系统调用过滤 (seccomp)',
                      info.Host.Security.SeccompEnabled ? '已启用' : '未启用',
                    ],
                    [
                      'AppArmor',
                      info.Host.Security.ApparmorEnabled ? '已启用' : '未启用',
                    ],
                    ['可绑定的 CPU', store.data.Limits.CPUs || '不可用'],
                    [
                      'CPU 时间配额',
                      store.data.Limits.Quota ? '可用' : '不可用',
                    ],
                    ['进程数上限', store.data.Limits.Pids ? '可用' : '不可用'],
                  ]"
                  :key="key"
                >
                  <dt>{{ key }}</dt>
                  <dd>{{ value }}</dd>
                </div>
              </dl>
            </div>
            <div class="metrics">
              <button
                aria-label="查看容器"
                @click="
                  page = 'Containers';
                  query = '';
                "
              >
                <span><Box />运行中容器<ArrowUpRight class="jump" /></span>
                <strong
                  >{{ active }} <i>/ {{ containers.length }}</i></strong
                >
                <progress
                  aria-label="运行中容器比例"
                  :value="active"
                  :max="containers.length || 1"
                />
              </button>
              <button
                aria-label="查看本地镜像"
                @click="
                  page = 'Images';
                  query = '';
                  catalog = false;
                "
              >
                <span><Layers />本地镜像<ArrowUpRight class="jump" /></span>
                <strong>{{ store.data?.Images?.length || 0 }}</strong>
                <small
                  >{{ info.Store.GraphDriverName || "—" }} · 存储驱动</small
                >
              </button>
              <div>
                <span><MemoryStick />空闲内存</span>
                <strong
                  >{{ info.Host.MemTotal ? bytes(info.Host.MemFree) : "—" }}
                  <i v-if="info.Host.MemTotal"
                    >/ {{ bytes(info.Host.MemTotal) }}</i
                  ></strong
                >
                <progress
                  aria-label="空闲内存比例"
                  :value="info.Host.MemFree || 0"
                  :max="info.Host.MemTotal || 1"
                />
              </div>
              <div>
                <span><HardDrive />引擎卷已用空间</span>
                <strong
                  >{{
                    info.Store.GraphRootAllocated
                      ? bytes(info.Store.GraphRootUsed)
                      : "—"
                  }}
                  <i v-if="info.Store.GraphRootAllocated"
                    >/ {{ bytes(info.Store.GraphRootAllocated) }}</i
                  ></strong
                >
                <progress
                  aria-label="引擎所在卷使用率"
                  :value="info.Store.GraphRootUsed || 0"
                  :max="info.Store.GraphRootAllocated || 1"
                />
              </div>
            </div>
            <details
              class="notice security-note"
              v-if="!info.Host.Security.SeccompEnabled"
            >
              <summary>
                <TriangleAlert />当前未启用
                seccomp，请只运行可信镜像。<ChevronRight />
              </summary>
              <p>
                seccomp 限制容器可调用的系统接口。若 DSM
                内核未编译此功能，安装套件或修改容器设置无法开启它。
              </p>
              <p>
                当前 AppArmor
                {{
                  info.Host.Security.ApparmorEnabled ? "已启用" : "未启用"
                }}。默认禁止提权等措施无法替代系统调用过滤。
              </p>
            </details>
          </template>
          <div class="notice" v-if="page === 'Pods' && !store.data?.PodMembers">
            <TriangleAlert />请先升级 NekoPod 本机管理服务以启用 Pod。
          </div>
          <small v-if="page === 'Containers' && !store.data?.Rebuild"
            >编辑与重建需本机服务 0.6.2 或更高版本。</small
          >
          <small v-if="page === 'Images' && !store.data?.RegistrySearch"
            >仓库搜索需本机服务 0.6.3 或更高版本。可直接按地址拉取。</small
          >
          <small
            v-if="
              page === 'Images' &&
              !browsing &&
              store.data?.RegistrySearch &&
              !store.data.RegistryAuth
            "
            >私有仓库登录需本机服务 0.6.4 或更高版本。</small
          >
          <small
            v-if="
              page === 'Images' &&
              !browsing &&
              store.data?.RegistryAuth &&
              !store.data.RegistryPush
            "
            >推送镜像需本机服务 0.6.7 或更高版本。</small
          >
          <section
            v-if="page !== 'overview'"
            v-show="!browsing"
            class="resource-panel"
            :aria-label="isContainer ? '容器列表' : title"
          >
            <div class="tools resource-tools">
              <div
                v-if="isContainer"
                class="state-filter"
                role="group"
                aria-label="按状态筛选"
              >
                <button
                  v-for="[key, text] in states"
                  :key="key"
                  :aria-pressed="stateFilter === key"
                  @click="stateFilter = key"
                >
                  {{ text }}
                </button>
              </div>
              <small v-else-if="page === 'Images' && resourceRows.length">
                使用中 {{ resourceRows.filter((r) => r.Containers).length }} /
                {{ resourceRows.length }}
              </small>
              <small v-else-if="page === 'Pods' && resourceRows.length"
                >运行中
                {{ resourceRows.filter((r) => r.Status === "Running").length }}
                / {{ resourceRows.length }}</small
              >
              <span class="grow"></span>
              <small v-if="filtered" class="matches"
                >{{ rows.length }} 项匹配</small
              >
              <div class="search">
                <Search /><input
                  v-model="query"
                  :placeholder="
                    isContainer
                      ? '搜索名称、镜像或 ID'
                      : page === 'Volumes'
                        ? '搜索存储卷名称'
                        : '搜索名称或 ID'
                  "
                  aria-label="搜索"
                  @keydown.esc="query = ''"
                />
                <button v-if="query" title="清空搜索" @click="query = ''">
                  <X />
                </button>
              </div>
            </div>
            <div
              class="table resource-table"
              :class="{
                'container-table': isContainer,
                'image-table': page === 'Images',
              }"
            >
              <table>
                <thead>
                  <tr>
                    <th>{{ isContainer ? "容器 / 镜像" : "名称" }}</th>
                    <th>
                      {{
                        isContainer
                          ? "端口映射"
                          : page === "Images"
                            ? "大小"
                            : page === "Pods"
                              ? "状态"
                              : "驱动"
                      }}
                    </th>
                    <th>
                      {{
                        isContainer
                          ? "状态"
                          : page === "Images"
                            ? "关联容器"
                            : page === "Networks"
                              ? "子网"
                              : page === "Pods"
                                ? "成员容器"
                                : "ID"
                      }}
                    </th>
                    <th>操作</th>
                  </tr>
                </thead>
                <ImageTransfer
                  v-if="page === 'Images' && store.data?.RegistrySearch"
                  :key="transferID"
                  :initial="startingTransfer"
                  :dismissed="dismissedTransfer"
                  @dismiss="dismissedTransfer = $event"
                  @busy="transferBusy = $event"
                  @visible="transferring = $event"
                  :retry="retryPull"
                />
                <tbody>
                  <tr v-for="r in rows" :key="r.Id || r.Name">
                    <td>
                      <div class="resource-name">
                        <component :is="resourceIcon" />
                        <div>
                          <button
                            v-if="isContainer && store.data?.ContainerDetails"
                            type="button"
                            class="text-link"
                            title="容器详情"
                            @click="showDetails(r)"
                          >
                            {{ name(r) }}</button><b v-else :title="name(r)">{{
                            name(r)
                          }}</b
                          ><small
                            v-if="isContainer && r.Image"
                            class="image-name"
                            :title="r.Image"
                            >{{ r.Image }}</small
                          ><small v-else-if="r.Id" :title="r.Id">{{
                            r.Id.slice(0, 12)
                          }}</small
                          ><small v-if="isContainer && r.PodName"
                            >Pod · {{ r.PodName }}</small
                          >
                        </div>
                      </div>
                    </td>
                    <td>
                      <template v-if="isContainer">
                        <PublishedPorts v-if="r.Ports?.length" :row="r" />
                        <small v-else>未发布端口</small>
                      </template>
                      <span
                        v-else-if="page === 'Pods'"
                        class="status"
                        :class="r.Status?.toLowerCase()"
                        >{{ podStates[r.Status || ""] || r.Status }}</span
                      >
                      <template v-else>{{
                        page === "Images" ? bytes(r.Size) : r.Driver
                      }}</template>
                    </td>
                    <td>
                      <template v-if="isContainer"
                        ><span
                          class="status"
                          :class="r.State"
                          :title="r.Status"
                          >{{ containerState(r.State) }}</span
                        ></template
                      ><button
                        v-else-if="
                          page === 'Images' &&
                          r.Containers &&
                          store.data?.ContainerDetails
                        "
                        class="text-link"
                        title="查看使用此镜像的容器"
                        @click="
                          page = 'Containers';
                          query = r.Id;
                        "
                      >
                        {{ r.Containers }} 个容器
                      </button>
                      <template v-else>{{
                        page === "Images"
                          ? r.Containers
                          : page === "Networks"
                            ? r.Subnets?.map((s) => s.Subnet).join(", ")
                            : page === "Pods"
                              ? (r.Members ?? "—")
                              : r.Id?.slice(0, 12) || "—"
                      }}</template>
                    </td>
                    <td>
                      <div class="ops">
                        <template v-if="isContainer && r.Owner">
                          <button
                            title="打开所属项目"
                            @click="
                              owner = r.Owner;
                              page = 'projects';
                            "
                          >
                            <FolderKanban />{{ r.Service }}
                          </button>
                          <button
                            v-if="!store.data?.ContainerDetails"
                            title="日志"
                            @click="open('logs', r)"
                          >
                            <ScrollText />
                          </button>
                        </template>
                        <template v-else-if="isContainer">
                          <button
                            v-if="
                              store.data?.Rebuild &&
                              r.State !== 'paused' &&
                              !/^np-backup-[a-f0-9]{24}$/.test(name(r))
                            "
                            title="编辑配置"
                            @click="open('rebuild', r)"
                          >
                            <Pencil />
                          </button>
                          <button
                            v-if="r.State === 'running'"
                            title="停止"
                            @click="open('stop', r)"
                          >
                            <Square /></button
                          ><button
                            v-else
                            :title="r.State === 'paused' ? '恢复运行' : '启动'"
                            @click="
                              open(
                                r.State === 'paused' ? 'unpause' : 'start',
                                r,
                              )
                            "
                          >
                            <Play />
                          </button>
                          <button
                            v-if="r.State === 'running'"
                            title="重启"
                            @click="open('restart', r)"
                          >
                            <RotateCw />
                          </button>
                          <button
                            v-if="r.State === 'running'"
                            title="暂停"
                            @click="open('pause', r)"
                          >
                            <Pause />
                          </button>
                          <button
                            v-if="!store.data?.ContainerDetails"
                            title="日志"
                            @click="open('logs', r)"
                          >
                            <ScrollText />
                          </button>
                          <button
                            v-if="
                              !store.data?.ContainerDetails &&
                              r.State === 'running'
                            "
                            title="统计"
                            @click="open('stats', r)"
                          >
                            <Activity />
                          </button>
                          <button
                            v-if="r.State !== 'paused' && r.State !== 'running'"
                            title="删除"
                            @click="open('rm', r)"
                          >
                            <Trash2 />
                          </button>
                        </template>
                        <template v-else-if="page === 'Images'"
                          ><button
                            v-if="store.data?.RegistryPush"
                            title="推送镜像"
                            :disabled="transferBusy"
                            @click="pushSource = r"
                          >
                            <ArrowUpFromLine /></button
                          ><button
                            class="use-image"
                            title="创建容器"
                            @click="open('create', r)"
                          >
                            <Plus />创建容器</button
                          ><button
                            v-if="!r.Containers"
                            title="删除镜像"
                            :disabled="transferBusy"
                            @click="open('rmi', r)"
                          >
                            <Trash2 /></button
                        ></template>
                        <template v-else-if="page === 'Pods'"
                          ><template v-if="r.Managed">
                            <button title="添加容器" @click="open('create', r)">
                              <Plus />
                            </button>
                            <button
                              v-if="r.Status !== 'Running'"
                              title="启动"
                              @click="open('pod-start', r)"
                            >
                              <Play />
                            </button>
                            <button
                              v-if="
                                !['Created', 'Exited', 'Stopped'].includes(
                                  r.Status || '',
                                )
                              "
                              title="停止"
                              @click="open('pod-stop', r)"
                            >
                              <Square />
                            </button>
                            <button
                              v-if="
                                !r.Members &&
                                ['Created', 'Exited', 'Stopped'].includes(
                                  r.Status || '',
                                )
                              "
                              title="删除"
                              @click="open('pod-rm', r)"
                            >
                              <Trash2 />
                            </button> </template
                          ><small v-else>仅查看</small></template
                        >
                        <button
                          v-else-if="
                            r.Name !== 'nekopod' &&
                            !(r.Owner && page === 'Networks')
                          "
                          title="删除"
                          @click="
                            open(
                              page === 'Networks' ? 'network-rm' : 'volume-rm',
                              r,
                            )
                          "
                        >
                          <Trash2 />
                        </button>
                      </div>
                    </td>
                  </tr>
                </tbody>
              </table>
            </div>
            <section
              class="empty resource-empty"
              v-if="!rows.length && !(page === 'Images' && transferring)"
            >
              <div class="empty-icon">
                <component :is="filtered ? SearchX : resourceIcon" />
              </div>
              <h2>
                {{
                  filtered
                    ? "未找到匹配项"
                    : "暂无" + (isContainer ? "容器" : title)
                }}
              </h2>
              <button v-if="filtered" @click="clearFilters">清除筛选</button>
              <template v-else>
                <p v-if="!isContainer || !store.data?.Images?.length">
                  {{ emptyHint }}
                </p>
                <p v-else>选择本地镜像，创建第一个容器。</p>
                <button
                  v-if="isContainer && !store.data?.Images?.length"
                  @click="
                    page = 'Images';
                    open('pull');
                  "
                >
                  <ArrowDownToLine />拉取镜像
                </button>
                <button
                  v-else-if="page === 'Images' && store.data?.RegistrySearch"
                  @click="catalog = true"
                >
                  <Search />搜索镜像
                </button>
              </template>
            </section>
          </section>
        </template>
      </template>
      <ContainerDetails
        v-if="detailsRow"
        :row="detailsRow"
        @close="closeDetails"
      >
        <template #actions>
          <button
            v-if="detailsRow.Owner && page !== 'projects'"
            @click="
              owner = detailsRow.Owner;
              page = 'projects';
            "
          >
            <FolderKanban />所属项目
          </button>
          <template v-else-if="!detailsRow.Owner">
            <button
              v-if="
                store.data?.Rebuild &&
                detailsRow.State !== 'paused' &&
                !/^np-backup-[a-f0-9]{24}$/.test(name(detailsRow))
              "
              @click="open('rebuild', detailsRow)"
            >
              <Pencil />编辑配置
            </button>
            <button
              v-if="detailsRow.State === 'running'"
              @click="open('stop', detailsRow)"
            >
              <Square />停止
            </button>
            <button
              v-else
              @click="
                open(
                  detailsRow.State === 'paused' ? 'unpause' : 'start',
                  detailsRow,
                )
              "
            >
              <Play />{{ detailsRow.State === "paused" ? "恢复运行" : "启动" }}
            </button>
          </template>
        </template>
      </ContainerDetails>
    </main>
    <div v-if="toast" class="toast" role="status">
      <CheckCircle2 />{{ toast }}
    </div>
    <div class="shade" v-if="modal" @click.self="close">
      <form
        role="dialog"
        class="resource-form"
        :class="{ wide: creating || ['logs', 'stats'].includes(modal) }"
        :aria-label="label[modal]"
        aria-modal="true"
        @submit.prevent="submit"
        autocomplete="off"
      >
        <header>
          <h2>{{ label[modal] }}</h2>
          <span class="grow"></span
          ><button
            type="button"
            title="关闭"
            @click="close"
            :disabled="pending"
          >
            <X />
          </button>
        </header>
        <article ref="article">
          <p v-if="caption && (!rebuild || preview)" class="caption">
            {{ caption }}
          </p>
          <template v-if="rebuild && !original"
            ><p v-if="pending">正在读取配置…</p></template
          >
          <template v-else-if="preview && original">
            <h3>确认重建</h3>
            <p class="notice">
              {{
                original.State === "running"
                  ? "重建会短暂停机，新容器启动失败时将尝试恢复原容器。"
                  : "重建后保持停止状态。"
              }}新容器不会继承原容器可写层中的文件。卷和共享目录不会被删除，数据变动无法回滚。
            </p>
            <div class="diff" v-if="preview.changes.length">
              <div class="pair">
                <small>当前配置</small><small>重建后</small>
              </div>
              <div v-for="(item, i) in preview.changes" :key="i">
                <strong>{{ item.Field }}</strong>
                <div class="pair">
                  <span>{{ item.Before || "—" }}</span><span>{{
                    item.After || "—"
                  }}</span>
                </div>
              </div>
            </div>
            <p v-else>配置未变，将按原配置重新创建容器。</p>
            <label class="check" v-if="!f.Pod"
              ><input
                type="checkbox"
                v-model="keepOld"
              />保留已停止的原容器（自动改名）</label
            >
            <p v-if="!keepOld" class="notice">
              重建成功后将移除原容器及其可写层。
            </p>
            <label
              >输入 {{ f.Target }} 确认重建<input
                required
                v-model="confirmation"
                autocomplete="off"
            /></label>
          </template>
          <template v-else-if="modal === 'pull'"
            ><label
              >镜像地址<input
                aria-label="完整镜像地址"
                required
                autocomplete="off"
                autocapitalize="none"
                spellcheck="false"
                maxlength="256"
                v-model.trim="f.Image"
                @input="issue = ''"
                placeholder="nginx:alpine 或 team/app:latest"
            /></label>
            <div
              class="pull-preview"
              v-if="pullImage && pullImage !== f.Image"
              aria-live="polite"
            >
              <ArrowDownToLine /><code>{{ pullImage }}</code>
            </div>
            <RegistryAccounts
              v-if="store.data?.RegistryAuth"
              :image="pullImage"
              @changed="browser?.updateHosts($event)"
              :proxy="f.Proxy"
              @connection="f.Proxy = $event" />
            <PullConnection v-model="f.Proxy"
          /></template>
          <template v-else-if="mode">
            <div :class="{ basics: creating }">
              <label
                >名称<input
                  v-model.trim="f.Target"
                  :readonly="rebuild"
                  required
                  pattern="[A-Za-z0-9][A-Za-z0-9_.\-]{0,95}"
              /></label>
              <template
                v-if="
                  modal === 'network-create' && store.data?.NetworkManagement
                "
              >
                <fieldset class="ip-fields">
                  <legend>IPv4</legend>
                  <label
                    >IPv4 子网<input
                      v-model.trim="f.Network"
                      placeholder="自动分配"
                  /></label>
                  <label
                    >IPv4 网关<input
                      v-model.trim="networkForm.Gateway"
                      placeholder="自动分配"
                  /></label>
                </fieldset>
                <fieldset class="ip-fields">
                  <legend>
                    <label class="check"
                      ><input type="checkbox" v-model="networkForm.IPv6" />启用
                      IPv6</label
                    >
                  </legend>
                  <template v-if="networkForm.IPv6">
                    <label
                      >IPv6 子网<input
                        v-model.trim="networkForm.IPv6Subnet"
                        placeholder="自动分配 /64"
                    /></label>
                    <label
                      >IPv6 网关<input
                        v-model.trim="networkForm.IPv6Gateway"
                        placeholder="自动分配"
                    /></label>
                  </template>
                </fieldset>
              </template>
              <label v-else-if="modal === 'network-create'"
                >IPv4 私有子网（/24）<input
                  required
                  v-model.trim="f.Network"
                  placeholder="10.210.32.0/24"
              /></label>
              <template v-if="creating">
                <label
                  >镜像<select required v-model="f.Image">
                    <option value="" disabled>请选择本地镜像</option>
                    <option
                      v-for="r in store.data?.Images"
                      :key="r.Id"
                      :value="r.Id"
                    >
                      {{ name(r) }}
                    </option>
                  </select></label
                ></template
              >
            </div>
            <div
              :class="{
                basics: creating && store.data?.Pods?.some((p) => p.Managed),
              }"
            >
              <template v-if="creating">
                <label v-if="store.data?.Pods?.some((p) => p.Managed)"
                  >所属 Pod<select v-model="f.Pod" :disabled="rebuild">
                    <option value="">独立容器</option>
                    <option
                      v-for="p in store.data?.Pods?.filter((p) => p.Managed)"
                      :key="p.Id"
                      :value="p.Id"
                    >
                      {{ p.Name }}
                    </option>
                  </select></label
                >
                <small v-if="f.Pod">网络和端口由 Pod 统一管理。</small>
              </template>
              <template v-if="modal === 'pod-create' || (creating && !f.Pod)">
                <small v-if="modal === 'pod-create'"
                  >成员共享网络和端口，删除 Pod 前需先移除成员。</small
                >
                <label
                  >网络<select required v-model="f.Network">
                    <option value="none">无网络</option>
                    <option
                      v-for="r in networkOptions"
                      :key="r.Name"
                      :value="r.Name"
                    >
                      {{ r.Name }}
                    </option>
                  </select></label
                >
              </template>
            </div>
            <div
              v-if="
                (modal === 'pod-create' || (creating && !f.Pod)) &&
                f.Network !== 'none'
              "
              class="port-settings"
            >
              <ImagePorts
                v-if="modal === 'create' && store.data?.ImagePorts && f.Image"
                :image="f.Image"
                v-model:host-port="f.HostPort"
                v-model:port="f.Port"
              />
              <div class="pair port-pair">
                <label
                  >NAS 端口<input
                    type="number"
                    v-model.number="f.HostPort"
                    placeholder="1024–65535"
                    :required="!!f.Port"
                    :min="f.HostPort || f.Port ? 1024 : 0"
                    max="65535" /></label
                ><label
                  >容器端口<input
                    type="number"
                    v-model.number="f.Port"
                    placeholder="1–65535"
                    :required="!!f.HostPort"
                    :min="f.HostPort || f.Port ? 1 : 0"
                    max="65535"
                /></label>
              </div>
              <label class="check"
                ><input type="checkbox" v-model="f.Loopback" />仅允许 NAS
                本机访问</label
              >
              <small v-if="!f.HostPort && !f.Port"
                >未发布端口，电脑无法直连。</small
              >
              <small v-else-if="!f.HostPort || !f.Port"
                >请同时填写 NAS 端口（1024–65535）和容器端口（1–65535）。</small
              >
              <small v-else-if="f.Loopback"
                >电脑无法直连。取消勾选后，可通过 NAS 的 IP 和端口
                {{ f.HostPort }} 访问。</small
              >
              <p v-else class="notice">
                将在所有 IPv4 地址监听端口 {{ f.HostPort }}，请检查防火墙。
              </p>
            </div>
            <template v-if="creating">
              <RuntimeProxy
                v-if="store.data?.RuntimeProxy"
                v-model="f.RuntimeProxy"
                :pod="!!f.Pod"
                :network="f.Pod ? '' : f.Network"
                :disabled="pending"
              />
              <small v-else-if="store.data?.ProxyProfiles"
                >运行时代理需要本机管理服务 0.6.8 或更高版本。</small
              >
              <ShareFolders v-if="store.data?.ShareMounts" v-model="f.Shares" />
              <details class="advanced-settings" :open="rebuild">
                <summary>
                  <Activity />资源、命名卷与启动参数 <ChevronRight />
                </summary>
                <div class="pair">
                  <label v-if="store.data?.Limits?.Quota"
                    >CPU 上限（1000 = 1 核）
                    <input
                      type="number"
                      min="0"
                      max="1024000"
                      v-model.number="f.CPUMilli"
                      required
                  /></label>
                  <label v-if="store.data?.Limits?.Pids"
                    >进程数上限（0 不限）
                    <input
                      type="number"
                      min="0"
                      max="4194304"
                      v-model.number="f.PidsLimit"
                      required
                  /></label>
                </div>
                <label v-if="store.data?.Limits?.CPUs"
                  >绑定 CPU（可用 {{ store.data.Limits.CPUs }}）<input
                    v-model.trim="f.CPUSet"
                    placeholder="例如 0 或 0-1,3"
                /></label>
                <div class="pair">
                  <label
                    >内存 MiB（0 不限）<input
                      type="number"
                      min="0"
                      v-model.number="f.Memory" /></label
                  ><label
                    >CPU 权重（0 默认）<input
                      type="number"
                      min="0"
                      v-model.number="f.CPUShares"
                  /></label>
                </div>
                <div class="pair">
                  <label
                    >命名卷<select v-model="f.Volume">
                      <option value="">不挂载</option>
                      <option v-for="v in store.data?.Volumes" :key="v.Name">
                        {{ v.Name }}
                      </option>
                    </select></label
                  ><label
                    >容器路径<input placeholder="/data" v-model="f.Mount"
                  /></label>
                </div>
                <label class="check"
                  ><input
                    type="checkbox"
                    :disabled="!f.Volume"
                    v-model="f.ReadOnly"
                  />只读挂载</label
                >
                <label v-if="rebuild && original?.ArgumentCount" class="check"
                  ><input
                    type="checkbox"
                    v-model="keepCommand"
                  />保留原启动命令（{{ original.ArgumentCount }} 个参数）</label
                >
                <label v-if="!rebuild || !keepCommand"
                  >启动命令（每行一个参数）<textarea
                    v-model="f.args"
                    placeholder="sleep&#10;3600"
                  ></textarea>
                </label>
                <label
                  >环境变量（每行 KEY=value）<small v-if="rebuild"
                    >仅填变量名保留原值，删除整行移除变量。</small
                  ><textarea v-model="f.env" spellcheck="false"></textarea>
                </label>
              </details> </template
          ></template>
          <pre v-else-if="['logs', 'stats'].includes(modal)">{{
            pending ? "正在读取…" : output
          }}</pre>
          <p class="notice" v-else-if="modal === 'volume-rm'">
            卷内数据将永久删除。请输入卷名确认。
          </p>
          <p v-else-if="!pending && modal === 'rm'" class="notice">
            容器可写层的数据将被删除。挂载的存储卷和共享目录会保留。
          </p>
          <p v-else-if="!pending">确定要{{ label[modal] }}？</p>
          <input
            v-if="modal === 'volume-rm'"
            v-model="f.Target"
            required
            placeholder="存储卷名称"
          />
          <div ref="issueBlock" class="error" role="alert" v-if="issue">
            {{ issue }}
          </div>
        </article>
        <footer>
          <button
            v-if="preview"
            type="button"
            @click="back"
            :disabled="pending"
          >
            返回修改
          </button>
          <button v-else type="button" @click="close" :disabled="pending">
            关闭</button
          ><button
            v-if="(!rebuild || original) && !['logs', 'stats'].includes(modal)"
            class="primary"
            :class="{
              destructive:
                modal === 'rm' || modal === 'rmi' || modal.endsWith('-rm'),
            }"
            :disabled="
              pending ||
              (modal === 'pull' && transferBusy) ||
              (!!preview && confirmation !== f.Target) ||
              (modal === 'volume-rm' && f.Target !== target)
            "
          >
            {{
              pending
                ? "执行中…"
                : rebuild
                  ? preview
                    ? "确认重建"
                    : "预览变更"
                  : label[modal]
            }}
          </button>
        </footer>
      </form>
    </div>
  </div>
</template>
<style scoped>
.pull-preview {
  display: flex;
  gap: 7px;
  align-items: center;
  margin: -5px 0 12px;
  color: var(--muted);
  font-size: 12px;
  overflow-wrap: anywhere;
  user-select: text;
}
.pull-preview svg {
  color: var(--blue);
  width: 14px;
  height: 14px;
}
button.text-link {
  color: var(--blue);
  padding: 0;
  background: none;
  border: none;
  font-weight: 600;
  text-align: left;
  min-height: 0;
  line-height: 1.5;
  display: block;
  max-width: 100%;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
button.text-link:hover {
  text-decoration: underline;
}
</style>
