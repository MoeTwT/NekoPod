<script setup lang="ts">
import {
  defineAsyncComponent,
  computed,
  ref,
  onMounted,
  onUnmounted,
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
  Sun,
  Moon,
  Monitor,
  Server,
  ShieldAlert,
  TriangleAlert,
  Bot,
  Cable,
} from "@lucide/vue";
import { useEngine, call, type Page, type Row, type ShareMount } from "./store";
import ShareFolders from "./ShareFolders.vue";
import PullConnection from "./PullConnection.vue";
import Proxies from "./Proxies.vue";
import Grants from "./Grants.vue";
const Projects = defineAsyncComponent(() => import("./Projects.vue"));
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
  ["proxies", "代理", Cable],
  ["mcp", "AI 管理", Bot],
] as const;
const page = ref<"proxies" | "projects" | Page | "overview" | "mcp">(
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
  Port: 0,
  HostPort: 0,
  Loopback: true,
  Proxy: "",
  args: "",
  env: "",
});
const f = ref(empty());
const title = computed(() => tabs.find((t) => t[0] === page.value)?.[1]);
const info = computed(() => store.data?.Info);
const containers = computed(() => store.data?.Containers || []);
const active = computed(
  () => containers.value.filter((c) => c.State === "running").length,
);
const name = (r: Row) => r.Names?.join(", ") || r.Name || r.Id?.slice(0, 12);
const bytes = (n = 0) =>
  n >= 2 ** 30
    ? (n / 2 ** 30).toFixed(1) + " GB"
    : (n / 2 ** 20).toFixed(1) + " MB";
const rows = computed(() =>
  (
    (page.value === "mcp" ||
    page.value === "proxies" ||
    page.value === "projects"
      ? []
      : page.value === "overview"
        ? containers.value
        : store.data?.[page.value]) || []
  ).filter((r) =>
    [name(r), r.Id, r.Image, r.Status, r.PodName]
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
      proxies: "",
      projects: "",
      overview: "create",
      Containers: "create",
      Images: "pull",
      Pods: store.data?.PodMembers ? "pod-create" : "",
      Volumes: "volume-create",
      Networks: "network-create",
      mcp: "",
    })[page.value],
);
const isContainer = computed(() =>
  ["Containers", "overview"].includes(page.value),
);
const mode = computed(() =>
  ["create", "pull", "network-create", "pod-create", "volume-create"].includes(
    modal.value,
  ),
);
let clock: number,
  flash: number,
  shown = true;
function visible(e: MessageEvent) {
  if (
    e.origin === location.origin &&
    e.source === parent &&
    e.data?.type === "nekopod-visible"
  )
    shown = e.data.visible;
}
onMounted(() => {
  store.refresh();
  window.addEventListener("message", visible);
  clock = window.setInterval(() => {
    if (
      !document.hidden &&
      shown &&
      !pending.value &&
      !editing.value &&
      !modal.value
    ) {
      if (store.data && ["proxies", "mcp"].includes(page.value)) return;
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
function open(a: string, r?: Row) {
  f.value = empty();
  target.value = r
    ? a === "volume-rm" || a === "network-rm"
      ? r.Name
      : r.Id
    : "";
  if (a === "network-create") f.value.Network = "";
  if (r && a === "create") {
    if (page.value === "Pods") f.value.Pod = r.Id;
    else f.value.Image = r.Id;
  }
  caption.value = r ? name(r) : "";
  modal.value = a;
  output.value = "";
  issue.value = "";
  if (["logs", "stats", "start", "unpause"].includes(a)) submit();
}
function close() {
  if (!pending.value) {
    modal.value = "";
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
    const member = modal.value === "create" && Pod;
    const podOptions = member ? { Pod, Network: "", Port: 0, HostPort: 0 } : {};
    const { CPUMilli, PidsLimit, CPUSet, Shares, ...common } = body;
    const res = await call({
      Action: modal.value,
      ...(mode.value
        ? {
            ...common,
            ...(modal.value === "create" && Shares.length ? { Shares } : {}),
            ...(CPUSet ? { CPUSet } : {}),
            ...(store.data?.Limits?.Quota ? { CPUMilli } : {}),
            ...(store.data?.Limits?.Pids ? { PidsLimit } : {}),
            ...podOptions,
            Env: env.split("\n").filter(Boolean),
            Command: args.split("\n").filter(Boolean),
          }
        : { Target: target.value }),
    });
    if (modal.value === "logs" || modal.value === "stats") {
      output.value = res || "暂无输出";
      return;
    }
    toast.value = label[modal.value] + "成功";
    clearTimeout(flash);
    flash = window.setTimeout(() => (toast.value = ""), 3500);
    modal.value = "";
    f.value = empty();
    await store.refresh();
  } catch (e) {
    issue.value = (e as Error).message;
  } finally {
    pending.value = false;
  }
}
</script>
<template>
  <div class="shell" :class="theme" @keydown.esc="close">
    <aside>
      <div class="brand">
        <img src="./logo.svg" alt="" /><strong>NekoPod</strong>
      </div>
      <nav>
        <button
          v-for="[key, text, icon] in tabs"
          :key="key"
          :disabled="editing"
          :class="{ chosen: key === page }"
          @click="
            owner = '';
            page = key;
            query = '';
          "
        >
          <component :is="icon" /><span>{{ text }}</span>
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
        ><small>v0.6.1 · 预览版</small>
      </footer>
    </aside>
    <main>
      <header>
        <h1>{{ title }}</h1>
        <div class="grow"></div>
        <small v-if="store.updated">更新于 {{ store.updated }}</small
        ><button title="刷新" @click="store.refresh" :disabled="store.loading">
          <RefreshCw :class="{ spin: store.loading }" /></button
        ><button v-if="store.data && add" class="primary" @click="open(add)">
          <component :is="add === 'pull' ? ArrowDownToLine : Plus" />{{
            label[add]
          }}
        </button>
      </header>
      <Grants v-if="page === 'mcp' && !store.error" />
      <Proxies
        v-else-if="page === 'proxies' && (editing || !!store.data)"
        @editing="editing = $event"
      />
      <Projects
        v-else-if="page === 'projects' && (editing || info?.Version?.Version)"
        :owner="owner"
        @editing="editing = $event"
        @logs="open('logs', $event)"
      />
      <section v-else-if="store.error" class="empty">
        <ShieldAlert />
        <h2>{{ store.error }}</h2>
        <button @click="store.refresh">重试</button>
      </section>
      <section v-else-if="!info" class="empty">
        <RefreshCw class="spin" />正在读取引擎状态…
      </section>
      <template v-else>
        <template v-if="page === 'overview'">
          <div class="engine">
            <Server /><b>Podman {{ info.Version.Version }}</b
            ><span class="status running">运行中</span><span class="grow"></span
            ><small
              >{{ info.Host.Arch }} · Linux {{ info.Host.Kernel }} · cgroup
              {{ info.Host.CgroupVersion }}</small
            >
          </div>
          <div class="metrics">
            <button @click="page = 'Containers'">
              <span>运行中容器</span
              ><strong
                >{{ active }} <i>/ {{ containers.length }}</i></strong
              ><progress :value="active" :max="containers.length || 1" />
            </button>
            <button @click="page = 'Images'">
              <span>镜像</span
              ><strong>{{ store.data?.Images?.length || 0 }}</strong
              ><small>存储驱动 {{ info.Store.GraphDriverName }}</small>
            </button>
            <div>
              <span>引擎所在存储卷</span
              ><strong
                >{{ bytes(info.Store.GraphRootUsed) }}
                <i>/ {{ bytes(info.Store.GraphRootAllocated) }}</i></strong
              ><progress
                :value="info.Store.GraphRootUsed"
                :max="info.Store.GraphRootAllocated || 1"
              />
            </div>
          </div>
          <details class="caps" v-if="store.data?.Limits">
            <summary>原生内核能力</summary>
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
                  ['CPU 时间配额', store.data.Limits.Quota ? '可用' : '不可用'],
                  ['进程数上限', store.data.Limits.Pids ? '可用' : '不可用'],
                ]"
                :key="key"
              >
                <dt>{{ key }}</dt>
                <dd>{{ value }}</dd>
              </div>
            </dl>
          </details>
          <div class="notice" v-if="!info.Host.Security.SeccompEnabled">
            <TriangleAlert />
            <div>
              当前未启用 seccomp，请只运行可信镜像。
              <details>
                <summary>为什么会有此提示？</summary>
                <p>
                  seccomp 用来限制容器可调用的系统接口。若 DSM
                  内核未编译此功能，安装套件或修改容器设置无法开启它。
                </p>
                <p>
                  当前 AppArmor
                  {{
                    info.Host.Security.ApparmorEnabled ? "已启用" : "未启用"
                  }}。NekoPod
                  创建的容器默认禁止提权，这些措施无法替代系统调用过滤。
                </p>
              </details>
            </div>
          </div>
        </template>
        <div class="notice" v-if="page === 'Pods' && !store.data?.PodMembers">
          <TriangleAlert />请先升级 NekoPod 本机管理服务以启用 Pod。
        </div>
        <div class="tools">
          <h2>
            {{ page === "overview" ? "容器" : title }}
            <small>{{ rows.length }}</small>
          </h2>
          <span class="grow"></span
          ><label class="search"
            ><Search /><input
              v-model="query"
              placeholder="搜索名称或 ID"
              aria-label="搜索"
          /></label>
        </div>
        <div class="table">
          <table>
            <thead>
              <tr>
                <th>名称</th>
                <th>
                  {{
                    isContainer
                      ? "镜像"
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
            <tbody>
              <tr v-for="r in rows" :key="r.Id || r.Name">
                <td>
                  <b :title="name(r)">{{ name(r) }}</b><small v-if="r.Id">{{
                    r.Id.slice(0, 12)
                  }}</small
                  ><small v-if="isContainer && r.PodName"
                    >Pod · {{ r.PodName }}</small
                  >
                </td>
                <td :title="r.Image">
                  {{
                    isContainer
                      ? r.Image
                      : page === "Images"
                        ? bytes(r.Size)
                        : page === "Pods"
                          ? r.Status
                          : r.Driver
                  }}
                </td>
                <td>
                  <template v-if="isContainer"
                    ><span class="status" :class="r.State" :title="r.Status">{{
                      r.State === "running"
                        ? "运行中"
                        : r.State === "exited"
                          ? "已停止"
                          : r.State === "paused"
                            ? "已暂停"
                            : r.State
                    }}</span
                    ><small
                      v-for="p in r.Ports"
                      :key="p.host_port + '/' + p.protocol"
                      >{{ p.host_ip || "0.0.0.0" }}:{{ p.host_port }} →
                      {{ p.container_port }}/{{ p.protocol || "tcp" }}</small
                    ></template
                  ><template v-else>{{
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
                      <button title="日志" @click="open('logs', r)">
                        <ScrollText />
                      </button>
                    </template>
                    <template v-else-if="isContainer">
                      <button
                        v-if="r.State === 'running'"
                        title="停止"
                        @click="open('stop', r)"
                      >
                        <Square /></button
                      ><button
                        v-else
                        title="启动或恢复"
                        @click="
                          open(r.State === 'paused' ? 'unpause' : 'start', r)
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
                      <button title="日志" @click="open('logs', r)">
                        <ScrollText />
                      </button>
                      <button
                        v-if="r.State === 'running'"
                        title="统计"
                        @click="open('stats', r)"
                      >
                        <Activity />
                      </button>
                      <button
                        v-else-if="r.State !== 'paused'"
                        title="删除"
                        @click="open('rm', r)"
                      >
                        <Trash2 />
                      </button>
                    </template>
                    <template v-else-if="page === 'Images'"
                      ><button title="创建容器" @click="open('create', r)">
                        <Plus /></button
                      ><button
                        v-if="!r.Containers"
                        title="删除镜像"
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
          <section class="empty" v-if="!rows.length">
            <Box />
            <h2>
              {{
                query ? "未找到匹配项" : "暂无" + (isContainer ? "容器" : title)
              }}
            </h2>
            <button
              v-if="isContainer && !query"
              @click="
                page = 'Images';
                open('pull');
              "
            >
              <ArrowDownToLine />拉取镜像
            </button>
          </section>
        </div>
      </template>
    </main>
    <div v-if="toast" class="toast" role="status">{{ toast }}</div>
    <div class="shade" v-if="modal" @click.self="close">
      <form role="dialog" aria-modal="true" @submit.prevent="submit">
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
        <article>
          <p v-if="caption" class="caption">{{ caption }}</p>
          <template v-if="modal === 'pull'"
            ><label
              >完整镜像地址<input
                required
                v-model.trim="f.Image"
                placeholder="docker.io/library/nginx:alpine"
            /></label>
            <PullConnection v-model="f.Proxy"
          /></template>
          <template v-else-if="mode"
            ><label
              >名称<input
                v-model.trim="f.Target"
                required
                pattern="[A-Za-z0-9][A-Za-z0-9_.\-]{0,95}"
            /></label>
            <label v-if="modal === 'network-create'"
              >IPv4 私有子网（/24）<input
                required
                v-model.trim="f.Network"
                placeholder="10.210.32.0/24"
            /></label>
            <template v-if="modal === 'create'">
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
              >
              <label v-if="store.data?.Pods?.some((p) => p.Managed)"
                >所属 Pod<select v-model="f.Pod">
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
              <small v-if="f.Pod"
                >共享 Pod 的网络和端口。内存限制和 CPU 权重按容器生效。</small
              >
            </template>
            <template
              v-if="modal === 'pod-create' || (modal === 'create' && !f.Pod)"
            >
              <small v-if="modal === 'pod-create'"
                >成员共享网络和端口，资源限制按容器设置。删除 Pod
                前需先移除成员。</small
              >
              <label
                >网络<select v-model="f.Network">
                  <option value="none">无网络</option>
                  <option
                    v-for="r in store.data?.Networks"
                    :key="r.Name"
                    :value="r.Name"
                  >
                    {{ r.Name }}
                  </option>
                </select></label
              >
              <template v-if="f.Network !== 'none'"
                ><div class="pair">
                  <label
                    >NAS 端口<input
                      type="number"
                      v-model.number="f.HostPort"
                      min="0"
                      max="65535" /></label
                  ><label
                    >容器端口<input
                      type="number"
                      v-model.number="f.Port"
                      min="0"
                      max="65535"
                  /></label>
                </div>
                <label class="check"
                  ><input type="checkbox" v-model="f.Loopback" />仅允许 NAS
                  本机访问</label
                >
                <p v-if="!f.Loopback && f.HostPort" class="notice">
                  将监听 NAS 所有 IPv4 地址。
                </p></template
              >
            </template>
            <template v-if="modal === 'create'">
              <ShareFolders v-if="store.data?.ShareMounts" v-model="f.Shares" />
              <details>
                <summary>资源、命名卷与启动参数</summary>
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
                  ><input type="checkbox" v-model="f.ReadOnly" />只读挂载</label
                >
                <label
                  >启动命令（每行一个参数）<textarea
                    v-model="f.args"
                    placeholder="sleep&#10;3600"
                  ></textarea>
                </label>
                <label
                  >环境变量（每行 KEY=value）<textarea
                    v-model="f.env"
                    spellcheck="false"
                  ></textarea>
                </label>
              </details> </template
          ></template>
          <pre v-else-if="['logs', 'stats'].includes(modal)">{{
            pending ? "正在读取…" : output
          }}</pre>
          <p class="notice" v-else-if="modal === 'volume-rm'">
            卷内数据将永久删除。请输入卷名确认。
          </p>
          <p v-else-if="!pending">确定要{{ label[modal] }}？</p>
          <input
            v-if="modal === 'volume-rm'"
            v-model="f.Target"
            required
            placeholder="存储卷名称"
          />
          <div class="error" v-if="issue">{{ issue }}</div>
        </article>
        <footer>
          <button type="button" @click="close" :disabled="pending">关闭</button
          ><button
            v-if="!['logs', 'stats'].includes(modal)"
            class="primary"
            :disabled="
              pending || (modal === 'volume-rm' && f.Target !== target)
            "
          >
            {{ pending ? "执行中…" : label[modal] }}
          </button>
        </footer>
      </form>
    </div>
  </div>
</template>
