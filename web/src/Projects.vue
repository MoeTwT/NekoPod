<script setup lang="ts">
import PublishedPorts from "./PublishedPorts.vue";
import { ref, computed, watch, onMounted, onBeforeUnmount } from "vue";
import {
  FolderKanban,
  FolderOpen,
  Plus,
  Play,
  Square,
  RotateCw,
  ScrollText,
  FileCode2,
  Download,
  Upload,
  Maximize2,
  Minimize2,
  X,
  Check,
  ArrowLeft,
  ChevronRight,
  RefreshCw,
  Trash2,
} from "@lucide/vue";
import {
  call,
  useEngine,
  containerState,
  type Row,
  type ShareMount,
  type ProxySettings,
} from "./store";
import FolderPicker from "./FolderPicker.vue";
import TaskProgress, { type Progress } from "./TaskProgress.vue";
import ChoiceMenu from "./ChoiceMenu.vue";
import ShareFolders from "./ShareFolders.vue";
import RegistryAccounts from "./RegistryAccounts.vue";
import RuntimeProxy from "./RuntimeProxy.vue";
import PullConnection from "./PullConnection.vue";
import ComposeEditor from "./ComposeEditor.vue";
type Project = {
  Directory?: string;
  Name: string;
  Revision: string;
  Owner: string;
  Deployed: boolean;
  Changed: boolean;
  Rollback: boolean;
};
type Preview = {
  RuntimeProxy?: ProxySettings;
  ContainerName?: string;
  User?: string;
  Name: string;
  Image: string;
  Depends?: string[];
  Ports?: {
    HostPort: number;
    Port: number;
    Loopback: boolean;
    Protocol: string;
  }[];
  CPUSet: string;
  CPUMilli: number;
  PidsLimit: number;
  Memory: number;
  Mounts?: string[];
  Shares?: ShareMount[];
};
type Job = {
  Progress?: Progress;
  Name: string;
  Action: string;
  Done: boolean;
  Error: string;
  ID: string;
};
const filenames = {
  YAML: "compose.yaml",
  Override: "compose.override.yaml",
  EnvFile: ".env",
};
type FileKey = keyof typeof filenames;
type Files = Record<FileKey, string> & {
  Directory?: string;
  RuntimeProxy?: ProxySettings;
};
const picking = ref(false);
type Choice = {
  ProjectOnly?: boolean;
  ComposeFiles?: string[];
  Path: string;
  Writable: boolean;
  Problem?: string;
};
const directories = ref<Choice[]>([]),
  exportConfirm = ref(false);
const selectedDir = computed(() =>
  directories.value.find((g) => g.Path === files.value.Directory && !g.Problem),
);
const sourceName = ref("");
const confirmImport = ref(false);
watch(sourceName, () => {
  confirmImport.value = false;
});
watch(selectedDir, (dir) => {
  sourceName.value = dir?.ComposeFiles?.[0] || "";
});
async function importExisting() {
  const dir = selectedDir.value?.Path;
  const source = sourceName.value;
  if (!dir || !source) return;
  const before = files.value.YAML;
  if (before.trim() && before !== template && !confirmImport.value) {
    confirmImport.value = true;
    return;
  }
  confirmImport.value = false;
  const yaml = await api("import", {
    Target: source,
    Files: { Directory: dir },
  });
  if (
    files.value.Directory !== dir ||
    files.value.YAML !== before ||
    typeof yaml !== "string"
  )
    throw Error("项目目录或编辑内容已变化，请重新读取");
  files.value.YAML = yaml;
  file.value = "YAML";
  diff.value = false;
  serial.value++;
  if (!name.value && !rev.value) {
    const folder = dir.split("/").pop() || "";
    if (/^[a-z0-9][a-z0-9_-]{0,31}$/.test(folder)) name.value = folder;
  }
}
async function loadDirectories() {
  directories.value = await call({
    Action: store.data?.FolderBrowser ? "folder-choices" : "share-list",
  });
}
function selectFolder(path: string) {
  files.value.Directory = path || undefined;
  picking.value = false;
  confirmImport.value = false;
}
async function browse() {
  await loadDirectories();
  picking.value = true;
}
async function refreshCapabilities() {
  // Keep this editor mounted and preserve unsaved YAML if the helper is restarting.
  const status = await call({ Action: "status" });
  if (!status.ProjectDirectory)
    throw Error("本机管理服务仍需升级到 0.6.7 或更高版本");
  store.data = status;
  await loadDirectories();
}
async function exportDraft() {
  const dir = files.value.Directory;
  if (!dir || !selectedDir.value?.Writable || !exportConfirm.value) return;
  if (!rev.value || dirty.value) await save();
  if (dirty.value) throw Error("草稿已变化，请重新确认");
  await api("export", {
    Target: name.value,
    Revision: rev.value,
    Confirm: dir,
  });
  exportConfirm.value = false;
  note.value = "配置已另存至项目目录";
}

const template = `services:
  web:
    image: docker.io/library/nginx:alpine
    ports:
      - "127.0.0.1:8080:80"
    restart: unless-stopped
`;
const props = defineProps<{ owner: string }>();
const emit = defineEmits<{ editing: [state: boolean]; logs: [row: Row] }>();
const store = useEngine();
const projects = ref<Project[]>([]),
  selected = ref(props.owner),
  working = ref(false),
  error = ref(""),
  note = ref(""),
  last = ref<Job>(),
  dismissedJob = ref(""),
  syncError = ref(""),
  loaded = ref(false);
const edit = ref(false),
  full = ref(false),
  file = ref<FileKey>("YAML"),
  diff = ref(false),
  input = ref<HTMLInputElement>(),
  serial = ref(0);
const name = ref(""),
  rev = ref(""),
  saved = ref(""),
  files = ref<Files>({ YAML: "", Override: "", EnvFile: "" }),
  original = ref<Files>(),
  plan = ref<Preview[]>();
const writeConfirmed = ref(false);
const hasWrites = computed(() =>
  plan.value?.some((s) => s.Shares?.some((m) => m.Writable)),
);
watch(plan, () => {
  writeConfirmed.value = false;
});
const action = ref(""),
  confirm = ref(""),
  proxy = ref(""),
  pull = ref(false),
  discard = ref(false);
// The editor and its footer can fit on screen while the result is below the fold.
const reviewBlock = ref<HTMLElement>();
const editorAlert = ref<HTMLElement>();
watch(
  [plan, error, discard],
  ([result, problem, dismiss]) => {
    if (problem || dismiss)
      editorAlert.value?.scrollIntoView({ block: "nearest" });
    else if (result) reviewBlock.value?.scrollIntoView({ block: "nearest" });
  },
  { flush: "post" },
);
const current = computed(() =>
  projects.value.find((x) => x.Owner === selected.value),
);
const members = (project: Project) =>
  store.data?.Containers?.filter((c) => c.Owner === project.Owner) || [];
const running = (project: Project) =>
  members(project).filter((c) => c.State === "running").length;
const dirty = computed(
  () => saved.value !== JSON.stringify([name.value, files.value]),
);
const tasks: Record<string, string> = {
  start: "启动",
  stop: "停止",
  restart: "重启",
  down: "清理",
  delete: "删除项目",
  purge: "彻底删除",
  rollback: "回退",
  deploy: "部署",
};
const taskProject = computed(() =>
  projects.value.find((p) => p.Name === last.value?.Name),
);
const taskTitle = computed(() => {
  const job = last.value;
  if (!job) return "";
  const label = tasks[job.Action.slice(8)] || "执行";
  return job.Done ? label + (job.Error ? "失败" : "完成") : "正在" + label;
});
const warnings: Record<string, string> = {
  stop: "停止所有服务，保留容器和数据。",
  restart: "按依赖顺序重启所有服务，期间会暂时中断访问。",
  down: "移除容器、独立网络和部署记录。保留草稿和命名卷。",
  delete:
    "移除容器、网络和项目文件，保留命名卷。重建同名项目不会自动复用旧卷。",
  purge:
    "永久删除项目文件、容器、网络和项目所属的命名卷。共享目录中的文件会保留。请先备份数据。",
  rollback:
    "用上次部署的配置和镜像重建容器，覆盖草稿。命名卷和共享目录的数据不会回退。",
};
const destructive = computed(() =>
  ["down", "delete", "purge"].includes(action.value),
);
const busy = computed(
  () => working.value || (!!last.value && !last.value.Done),
);
const api = (a: string, data: object = {}) =>
  call({ Action: "project-" + a, ...data });
let timer = 0,
  live = true,
  loading = false;
async function load() {
  if (loading || !live || !store.data?.Compose) return;
  loading = true;
  const before = last.value;
  try {
    const r = await api("list");
    if (!live || before?.ID !== last.value?.ID) return;
    const j: Job | undefined = r.Last;
    if (j?.Done && (before?.ID !== j.ID || !before.Done)) {
      // Update the actual container states before displaying the final result.
      await store.refresh();
      if (!live || before?.ID !== last.value?.ID) return;
    }
    projects.value = r.Projects;
    last.value = j;
    syncError.value = "";
    loaded.value = true;
    if (!current.value) selected.value = "";
  } catch (e) {
    syncError.value = (e as Error).message;
  } finally {
    loading = false;
    clearTimeout(timer);
    if (live && last.value && !last.value.Done)
      timer = window.setTimeout(load, 1100);
  }
}
onMounted(load);
watch(
  () => store.updated,
  () => {
    if (!edit.value && !working.value) load();
  },
);
onBeforeUnmount(() => {
  live = false;
  clearTimeout(timer);
});
watch(
  [name, files],
  () => {
    plan.value = undefined;
    note.value = "";
    discard.value = false;
    exportConfirm.value = false;
    confirmImport.value = false;
    error.value = "";
  },
  { deep: true },
);
function clear() {
  error.value = "";
  note.value = "";
}
async function perform(fn: () => Promise<void>) {
  if (busy.value) return;
  clear();
  working.value = true;
  try {
    await fn();
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    working.value = false;
  }
}
function open(p?: Project) {
  perform(async () => {
    const r = p ? await api("get", { Target: p.Name }) : undefined;
    name.value = p?.Name || "";
    rev.value = r?.Revision || "";
    files.value = r?.Draft || { YAML: template, Override: "", EnvFile: "" };
    original.value = r?.Active?.Files;
    file.value = "YAML";
    diff.value = false;
    serial.value++;
    full.value = false;
    proxy.value = "";
    pull.value = false;
    plan.value = undefined;
    saved.value = JSON.stringify([name.value, files.value]);
    edit.value = true;
    emit("editing", true);
    picking.value = false;
    directories.value = [];
    if (store.data?.ProjectDirectory) await loadDirectories();
  });
}
function close() {
  if (working.value) return;
  if (dirty.value && !discard.value) {
    discard.value = true;
    return;
  }
  edit.value = false;
  emit("editing", false);
  clear();
  discard.value = false;
  proxy.value = "";
  files.value = { YAML: "", Override: "", EnvFile: "" };
  original.value = undefined;
  load();
}
async function save() {
  if (files.value.RuntimeProxy && !files.value.RuntimeProxy.Endpoint)
    throw Error("请填写运行时代理地址，或选择关闭运行时代理");
  const contents = JSON.stringify([name.value, files.value]);
  const p: Project = await api("save", {
    Target: name.value,
    Revision: rev.value,
    Files: files.value,
  });
  rev.value = p.Revision;
  selected.value = p.Owner;
  saved.value = contents;
  note.value = "草稿已保存";
  await load();
}
async function validate() {
  if (
    !store.data?.ProjectDirectory &&
    /(^|[,{\s])container_name\s*:/m.test(
      files.value.YAML + "\n" + files.value.Override,
    )
  )
    await refreshCapabilities();
  const contents = JSON.stringify([name.value, files.value]);
  const preview = await api("validate", {
    Target: name.value,
    Files: files.value,
  });
  // Version 0.5.0 returned one TCP binding directly on each service.
  if (contents === JSON.stringify([name.value, files.value]))
    plan.value = preview.map(
      (
        s: Preview & { HostPort?: number; Port?: number; Loopback?: boolean },
      ) =>
        s.HostPort && !s.Ports
          ? {
              ...s,
              Ports: [
                {
                  HostPort: s.HostPort,
                  Port: s.Port,
                  Loopback: s.Loopback,
                  Protocol: "tcp",
                },
              ],
            }
          : s,
    );
}
function ask(a: string) {
  clear();
  action.value = a;
  confirm.value = "";
}
function submit(a: string) {
  perform(async () => {
    if (a === "deploy" && hasWrites.value && !writeConfirmed.value)
      throw Error("请确认共享目录的写入权限");
    if (a === "deploy" && (!rev.value || dirty.value)) await save();
    if (a === "deploy" && (!plan.value || dirty.value))
      throw Error("配置已变化，请重新校验");
    const j = await api(a, {
      Target: a === "deploy" ? name.value : current.value?.Name,
      Revision: a === "deploy" ? rev.value : current.value?.Revision,
      Confirm: confirm.value,
      Pull: a === "deploy" && pull.value,
      Proxy: a === "deploy" ? proxy.value : "",
    });
    last.value = j;
    note.value = "";
    action.value = "";
    proxy.value = "";
    edit.value = false;
    emit("editing", false);
    files.value = { YAML: "", Override: "", EnvFile: "" };
    original.value = undefined;
    await load();
    if (live && !j.Done) {
      clearTimeout(timer);
      timer = window.setTimeout(load, 800);
    }
  });
}
function upload() {
  const f = input.value?.files?.[0];
  if (!f) return;
  const k = file.value;
  input.value!.value = "";
  perform(async () => {
    if (f.size > 131072) throw Error("文件不能超过 128 KiB");
    files.value[k] = await f.text();
    serial.value++;
  });
}
function download() {
  const a = document.createElement("a");
  a.download = filenames[file.value];
  a.href = URL.createObjectURL(
    new Blob([files.value[file.value]], { type: "text/plain" }),
  );
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 3000);
}
</script>
<template>
  <div v-if="!store.data?.Compose && !edit" class="notice">
    当前本机管理服务不支持 Compose，请同步更新服务。
  </div>
  <section v-else class="projects">
    <p v-if="!store.data?.Limits && !edit" class="notice">
      兼容模式下，每个服务仅支持一个 TCP 端口。更新本机管理服务后可使用多端口和
      UDP。
    </p>
    <div v-if="!edit" class="tools project-tools">
      <button
        v-if="current"
        @click="
          selected = '';
          clear();
        "
      >
        <ArrowLeft />全部项目
      </button>
      <span v-else-if="projects.length" class="muted"
        >{{ projects.length }} 个项目</span
      >
      <span class="grow" />
      <button
        v-if="current"
        :disabled="busy"
        class="primary"
        @click="open(current)"
      >
        <FileCode2 />编辑与部署
      </button>
      <button v-else :disabled="busy" class="primary" @click="open()">
        <Plus />新建项目
      </button>
    </div>
    <div v-if="!edit && !action">
      <TaskProgress
        v-if="
          last?.ID &&
          last.ID !== dismissedJob &&
          (!last.Done || !current || current.Name === last.Name)
        "
        :key="last.ID"
        :title="taskTitle"
        :subject="last.Name"
        :done="last.Done"
        :progress="last.Progress"
        :error="last.Error"
        @dismiss="dismissedJob = last.ID"
      >
        <template #actions>
          <button
            v-if="
              last.Done &&
              last.Error &&
              last.Action === 'project-deploy' &&
              taskProject
            "
            :disabled="busy"
            @click="open(taskProject)"
          >
            <FileCode2 />检查配置
          </button>
          <button
            v-else-if="taskProject && taskProject !== current"
            @click="selected = taskProject.Owner"
          >
            查看项目
          </button>
        </template>
      </TaskProgress>
      <p v-if="syncError" role="alert" class="error">
        {{ syncError }} <button @click="load">重试</button>
      </p>
      <p v-if="error" role="alert" class="error">{{ error }}</p>
      <p v-else-if="note" class="success">{{ note }}</p>
      <template v-if="current">
        <div class="project-info">
          <div class="project-title">
            <FolderKanban />
            <div>
              <h2>{{ current.Name }}</h2>
              <small v-if="current.Directory">{{ current.Directory }}</small>
            </div>
            <span class="status" :class="{ running: running(current) }">{{
              current.Deployed
                ? running(current) + " / " + members(current).length + " 运行中"
                : "草稿"
            }}</span><small v-if="current.Deployed && current.Changed"
              >有未部署的改动</small
            >
          </div>
          <div class="actions service-controls" v-if="current.Deployed">
            <button
              :disabled="busy || running(current) === members(current).length"
              @click="submit('start')"
            >
              <Play />启动
            </button>
            <button
              :disabled="
                busy ||
                !members(current).some((c) =>
                  ['running', 'paused'].includes(c.State || ''),
                )
              "
              @click="ask('stop')"
            >
              <Square />停止
            </button>
            <button :disabled="busy" @click="ask('restart')">
              <RotateCw />重启
            </button>
            <button
              v-if="current.Rollback"
              :disabled="busy"
              @click="ask('rollback')"
            >
              回退到上一版
            </button>
          </div>
        </div>
        <div v-if="members(current).length" class="table services">
          <table>
            <thead>
              <tr>
                <th>服务 / 镜像</th>
                <th>状态</th>
                <th>端口映射</th>
                <th>操作</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="c in members(current)" :key="c.Id">
                <td :title="c.Service">
                  <b>{{ c.Service }}</b><small :title="c.Image">{{
                    c.Image
                  }}</small>
                </td>
                <td>
                  <span class="status" :class="c.State">{{
                    containerState(c.State)
                  }}</span>
                </td>
                <td>
                  <PublishedPorts v-if="c.Ports?.length" :row="c" />
                  <small v-else>未发布</small>
                </td>
                <td>
                  <button title="服务日志" @click="emit('logs', c)">
                    <ScrollText />日志
                  </button>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-else-if="!busy" class="empty">项目尚未部署</div>
        <details class="cleanup" :key="current.Owner">
          <summary><ChevronRight />清理与删除</summary>
          <div class="actions">
            <button
              v-if="current.Deployed"
              :disabled="busy"
              @click="ask('down')"
            >
              清理容器和网络</button
            ><button :disabled="busy" @click="ask('delete')">删除项目</button
            ><button class="danger" :disabled="busy" @click="ask('purge')">
              <Trash2 />彻底删除
            </button>
          </div>
        </details>
      </template>
      <div v-else-if="projects.length" class="list">
        <button
          v-for="p in projects"
          :key="p.Owner"
          @click="
            selected = p.Owner;
            clear();
          "
        >
          <FolderKanban /><span class="project-identity"
            ><b>{{ p.Name }}</b
            ><small v-if="p.Directory" :title="p.Directory" class="path">{{
              p.Directory
            }}</small
            ><small v-if="p.Changed && p.Deployed">有未部署的改动</small></span
          ><span class="status" :class="{ running: running(p) }">{{
            p.Deployed
              ? running(p) + " / " + members(p).length + " 运行中"
              : "草稿"
          }}</span
          ><ChevronRight />
        </button>
      </div>
      <div
        v-else-if="loaded && !error && !syncError && !busy"
        class="resource-panel empty resource-empty"
      >
        <div class="empty-icon"><FolderKanban /></div>
        <h2>暂无 Compose 项目</h2>
      </div>
    </div>
    <div class="shade" v-if="edit" @keydown.esc.stop>
      <form
        :class="['workspace', { full }]"
        @submit.prevent="perform(validate)"
      >
        <header>
          <span class="project-icon"><FolderKanban /></span>
          <h2>{{ rev ? "编辑项目" : "新建项目" }}</h2>
          <span class="grow" /><small>{{ dirty ? "未保存" : note }}</small
          ><button type="button" title="切换全屏" @click="full = !full">
            <Minimize2 v-if="full" /><Maximize2 v-else /></button
          ><button
            type="button"
            title="关闭编辑器"
            :disabled="working"
            @click="close"
          >
            <X />
          </button>
        </header>
        <div class="body">
          <div class="identity">
            <label class="name-input" for="project-name"
              >项目名称<input
                id="project-name"
                required
                v-model.trim="name"
                :disabled="!!rev || working"
                placeholder="例如 home-web"
                maxlength="32"
            /></label>
            <div class="folder-input">
              <div class="field-title">
                <label for="project-directory">项目目录（.）</label
                ><small v-if="selectedDir">{{
                  selectedDir.Writable ? "读写" : "只读"
                }}</small>
              </div>
              <div class="field">
                <button
                  type="button"
                  id="project-directory"
                  :title="files.Directory || '选择 NAS 文件夹'"
                  :disabled="working || !store.data?.ProjectDirectory"
                  @click="perform(browse)"
                >
                  <FolderOpen /><span :class="{ muted: !files.Directory }">{{
                    files.Directory ||
                    (store.data?.ProjectDirectory
                      ? "选择 NAS 文件夹"
                      : "本机管理服务需升级")
                  }}</span
                  ><b>浏览</b>
                </button>
                <button
                  type="button"
                  class="reset"
                  v-if="files.Directory"
                  :disabled="working"
                  @click="selectFolder('')"
                  title="清除项目目录"
                >
                  <X />
                </button>
                <button
                  v-if="!store.data?.FolderBrowser"
                  type="button"
                  :disabled="working"
                  @click="perform(refreshCapabilities)"
                >
                  <RefreshCw />重新检测
                </button>
              </div>
            </div>
          </div>
          <FolderPicker
            v-if="picking"
            :current="files.Directory"
            :choices="directories"
            @close="picking = false"
            @changed="directories = $event"
            @select="selectFolder"
          />
          <small v-if="files.Directory && !selectedDir" class="error"
            >目录不可用，请重新选择。</small
          >
          <small v-else-if="files.Directory" class="resolved"
            >示例 <code>./data</code> → {{ files.Directory }}/data<span
              v-if="original && original.Directory !== files.Directory"
            >
              · 更改目录不会迁移数据</span
            ></small
          >
          <div v-if="selectedDir?.ComposeFiles?.length" class="source-row">
            <FileCode2 /><span v-if="selectedDir.ComposeFiles.length === 1">{{
              sourceName
            }}</span>
            <ChoiceMenu
              v-else
              class="existing"
              v-model="sourceName"
              label="已有配置"
              :items="
                selectedDir.ComposeFiles.map((v) => ({ value: v, label: v }))
              "
              :disabled="working"
            />
            <button
              type="button"
              :disabled="working"
              @click="perform(importExisting)"
            >
              {{ confirmImport ? "确认替换编辑内容" : "读取到编辑器" }}
            </button>
            <button
              v-if="confirmImport"
              type="button"
              @click="confirmImport = false"
            >
              取消
            </button>
            <small v-if="confirmImport">仅替换编辑器中的主文件。</small>
          </div>
          <div class="configs">
            <RuntimeProxy
              v-if="store.data?.RuntimeProxy"
              v-model="files.RuntimeProxy"
              project
              :disabled="working"
            />
            <ShareFolders
              v-if="store.data?.ShareMounts && file !== 'EnvFile'"
              compose
            />
          </div>
          <div class="actions files">
            <button
              type="button"
              v-for="(v, k) in filenames"
              :key="k"
              :class="{ chosen: file === k }"
              @click="file = k"
            >
              {{ v
              }}{{ original && files[k] !== original[k] ? " •" : "" }}</button
            ><span class="grow" />
            <label v-if="original" class="check"
              ><input type="checkbox" v-model="diff" />对比已部署版本</label
            >
            <button
              v-if="selectedDir?.Writable && !selectedDir.ComposeFiles?.length"
              type="button"
              :disabled="working"
              @click="exportConfirm = !exportConfirm"
            >
              另存到项目目录
            </button>
            <input hidden ref="input" type="file" @change="upload" /><button
              type="button"
              title="导入当前文件"
              :disabled="working"
              @click="input?.click()"
            >
              <Upload /></button
            ><button type="button" title="导出当前文件" @click="download">
              <Download />
            </button>
          </div>
          <div class="notice" v-if="exportConfirm">
            将保存草稿，并在 {{ files.Directory }} 新建 compose.yaml
            和其他非空配置文件（含
            .env）。文件可能含明文凭据，已有同名文件时停止。
            <button
              type="button"
              :disabled="working"
              @click="perform(exportDraft)"
            >
              确认另存
            </button>
            <button
              type="button"
              :disabled="working"
              @click="exportConfirm = false"
            >
              取消
            </button>
          </div>
          <ComposeEditor
            :inert="working"
            :key="file + serial + diff"
            :value="files[file]"
            :env="file === 'EnvFile'"
            :original="diff ? original?.[file] : undefined"
            @change="files[file] = $event"
          />
          <small v-if="file === 'EnvFile'"
            >管理员可读取 .env，请勿填写敏感凭据。</small
          >
          <div class="review" v-if="plan" ref="reviewBlock">
            <div class="actions"><Check /><b>校验通过 · 启动顺序</b></div>
            <div class="service" v-for="(s, i) in plan" :key="s.Name">
              <b>{{ i + 1 }}. {{ s.Name }}</b> · {{ s.Image }}
              <span v-if="s.ContainerName"> · 容器 {{ s.ContainerName }}</span
              ><span v-if="s.User"> · 用户 {{ s.User }}</span>
              <div
                v-for="p in s.Ports"
                :key="p.HostPort + '/' + p.Protocol"
                class="preview-port"
              >
                <code
                  >{{ p.Loopback ? "127.0.0.1" : "0.0.0.0" }}:{{ p.HostPort }} →
                  {{ p.Port }}/{{ p.Protocol }}</code
                >
                <span v-if="p.Loopback" class="local-only"
                  >仅 NAS 本机，电脑无法直连</span
                >
                <span v-else>监听所有 IPv4 地址</span>
              </div>
              <span v-if="s.Memory"> · {{ s.Memory }} MiB</span>
              <span v-if="s.CPUSet"> · 绑定 CPU {{ s.CPUSet }}</span>
              <span v-if="s.CPUMilli"> · {{ s.CPUMilli / 1000 }} 核</span>
              <span v-if="s.PidsLimit"> · 最多 {{ s.PidsLimit }} 个进程</span>
              <span v-if="s.Mounts?.length"> · {{ s.Mounts.join("、") }}</span>
              <div v-if="s.RuntimeProxy">
                {{
                  s.RuntimeProxy.Transparent
                    ? "透明代理 · IPv4 TCP"
                    : "运行时代理"
                }}
                {{ s.RuntimeProxy.Endpoint
                }}<template v-if="s.RuntimeProxy.NoProxy">
                  · 绕过 {{ s.RuntimeProxy.NoProxy }}</template
                >
              </div>
              <div v-else-if="files.RuntimeProxy">不注入运行时代理</div>
              <div v-for="m in s.Shares" :key="m.Target">
                <template
                  v-if="
                    files.Directory &&
                    (m.Source === files.Directory ||
                      m.Source.startsWith(files.Directory + '/'))
                  "
                  ><code>.{{ m.Source.slice(files.Directory.length) }}</code>
                  = </template
                >{{ m.Source }} → {{ m.Target }} ·
                {{ m.Writable ? "读写" : "只读" }}
              </div>
            </div>
            <label v-if="hasWrites" class="notice check"
              ><input
                type="checkbox"
                v-model="writeConfirmed"
              />允许服务修改或删除读写目录中的文件</label
            >
            <p
              v-if="plan.some((s) => s.Ports?.some((p) => !p.Loopback))"
              class="notice"
            >
              对外开放端口前，请检查 NAS 防火墙规则。
            </p>
            <small v-if="!plan.some((s) => s.Ports?.length)"
              >未发布端口，电脑无法直接访问这些服务。</small
            >
            <div class="actions options">
              <label class="check"
                ><input type="checkbox" v-model="pull" />重新拉取镜像</label
              ><PullConnection v-model="proxy" /><RegistryAccounts
                v-if="store.data?.RegistryAuth"
                :proxy="proxy"
              />
            </div>
            <small v-if="original"
              >部署将重建容器，仅保存在容器可写层的数据会丢失。请先备份。</small
            >
          </div>
          <div v-if="error || discard" ref="editorAlert" class="editor-alert">
            <p v-if="error" class="error" role="alert">{{ error }}</p>
            <p v-if="discard" class="notice">
              放弃尚未保存的改动？<button
                type="button"
                @click="discard = false"
              >
                继续编辑</button
              ><button type="button" @click="close">放弃改动</button>
            </p>
          </div>
        </div>
        <footer>
          <button type="button" :disabled="working" @click="perform(save)">
            保存草稿</button
          ><button :disabled="working" :class="{ primary: !plan }">
            校验配置</button
          ><button
            v-if="plan"
            type="button"
            :disabled="working || (hasWrites && !writeConfirmed)"
            class="primary"
            @click="submit('deploy')"
          >
            {{ original ? "确认重新部署" : "确认部署" }}
          </button>
        </footer>
      </form>
    </div>
    <div v-if="action && current" class="shade">
      <form @submit.prevent="submit(action)">
        <header>
          <h2>{{ tasks[action] }} · {{ current.Name }}</h2>
        </header>
        <article>
          <p>{{ warnings[action] }}</p>
          <label v-if="destructive"
            >输入项目名 {{ current.Name }} 确认<input
              v-model="confirm"
              autocomplete="off"
          /></label>
          <p class="error" v-if="error">{{ error }}</p>
        </article>
        <footer>
          <button
            type="button"
            @click="
              action = '';
              clear();
            "
          >
            取消</button
          ><button
            class="primary"
            :disabled="busy || (destructive && confirm !== current.Name)"
          >
            确认{{ tasks[action] }}
          </button>
        </footer>
      </form>
    </div>
  </section>
</template>
<style scoped>
.list {
  display: grid;
  gap: 8px;
  margin-top: 14px;
}
.list button,
.project-title {
  padding: 16px;
  text-align: left;
  gap: 12px;
}
.list button > svg:first-child,
.project-title svg,
.review svg {
  color: var(--blue);
}
.project-title,
.name,
.actions {
  display: flex;
  align-items: center;
  gap: 9px;
  flex-wrap: wrap;
}
.project-title {
  min-width: 0;
  flex: 1 1 260px;
  padding: 0;
}
.project-info {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: var(--radius) var(--radius) 0 0;
  padding: 15px 16px;
  margin-top: 14px;
}
.project-title > svg,
.list button > svg:first-child {
  width: 34px;
  height: 34px;
  padding: 8px;
  border-radius: 9px;
  background: var(--tint);
}
.project-identity {
  display: grid;
  gap: 3px;
  min-width: 0;
  flex: 1;
}
.project-identity b {
  overflow: hidden;
  text-overflow: ellipsis;
}
.project-title h2 {
  margin-bottom: 3px;
}
.project-tools {
  margin-top: 0;
}
.cleanup summary {
  margin: 16px 0 10px;
  gap: 5px;
  display: flex;
  align-items: center;
  width: fit-content;
  list-style: none;
  font-size: 13px;
  color: var(--muted);
}
.cleanup[open] summary svg {
  transform: rotate(90deg);
}
.danger {
  color: var(--danger);
}

.success {
  color: var(--good);
}
.services {
  background: var(--surface);
  border: 1px solid var(--line);
  border-top: 0;
  border-radius: 0 0 var(--radius) var(--radius);
}
.services table {
  min-width: 0;
}
.services th:first-child,
.services td:first-child {
  padding-left: 16px;
}
.services th:last-child,
.services td:last-child {
  width: 100px;
  text-align: right;
  padding-right: 16px;
}
.services td:last-child button {
  margin-left: auto;
}
.services th:nth-child(2) {
  width: 90px;
}
.services th:nth-child(3) {
  width: 34%;
}
.services td {
  font-size: 13px;
}
.services tr:last-child td {
  border-bottom: 0;
}
.services td b {
  font-weight: 600;
}
@media (max-width: 730px) {
  .services thead {
    display: none;
  }
  .services table,
  .services tbody,
  .services td {
    display: block;
  }
  .services tr {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 8px 12px;
    padding: 12px 14px;
    border-top: 1px solid var(--line);
    align-items: center;
  }
  .services tr:first-child {
    border-top: 0;
  }
  .services tr td,
  .services tr td:first-child,
  .services tr td:last-child {
    border: 0;
    width: auto;
    padding: 0;
  }
  .services tr td:nth-child(2) {
    text-align: right;
  }
  .project-info {
    padding: 12px 14px;
  }
  .service-controls {
    gap: 6px;
  }
  .service-controls button {
    padding: 5px 9px;
    font-size: 13px;
  }
  .list button {
    padding: 12px 10px;
    gap: 7px;
  }
}
.source-row,
.source-row label {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
.source-row {
  flex-shrink: 0;
}
.source-row small {
  flex: 1;
  min-width: 180px;
}
.path {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  min-width: 0;
}
.body small {
  overflow-wrap: anywhere;
}

.identity {
  display: grid;
  grid-template-columns: minmax(158px, 1fr) minmax(0, 2.1fr);
  gap: 18px;
  align-items: end;
  flex: none;
}
.field,
.field-title,
.project-icon,
.configs {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.field-title {
  justify-content: space-between;
}
.identity label,
.files label {
  font-size: 13px;
  font-weight: 500;
}
.name-input,
.folder-input {
  display: grid;
  gap: 6px;
  min-width: 0;
}
.name-input input,
#project-directory,
.reset {
  height: 38px;
  font-size: 14px;
}
#project-directory {
  flex: 1;
  justify-content: flex-start;
  min-width: 0;
}
#project-directory span {
  flex: 1;
  text-align: left;
  overflow: hidden;
  text-overflow: ellipsis;
}
#project-directory b {
  font-size: 13px;
  color: var(--blue);
  font-weight: 550;
}
#project-directory svg,
.source-row > svg,
.workspace header .project-icon {
  color: var(--blue);
}
.project-icon {
  background: var(--tint);
  border-radius: 8px;
  padding: 8px;
}
.muted {
  color: var(--muted);
}
.resolved {
  margin-top: -3px;
  user-select: text;
}
.source-row {
  background: var(--nav);
  font-size: 13px;
  border-radius: 8px;
  padding: 6px 10px;
}
.source-row button {
  padding: 4px 9px;
  font-size: 12px;
}
.source-row .existing {
  width: min(225px, 100%);
}
.configs {
  flex: none;
  align-items: start;
  flex-wrap: wrap;
}
.configs :deep(.settings-panel) {
  flex: 1 1 260px;
}
.configs :deep(.settings-panel[open]) {
  flex-basis: 100%;
}
.workspace .files {
  border-bottom: 1px solid var(--line);
  gap: 5px;
  padding: 0 0 6px;
  font-size: 12px;
}
.workspace .files button {
  border-color: transparent;
  background: transparent;
}
.workspace .files button.chosen,
.workspace .files button:hover {
  background: var(--tint);
  color: var(--blue);
}
.workspace .files button.chosen {
  font-weight: 600;
}
.workspace .review {
  padding: 12px 14px;
  background: var(--nav);
  border-radius: 10px;
  border: 1px solid var(--line);
}
.preview-port {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 10px;
  align-items: baseline;
}
.preview-port span {
  font-size: 12px;
  color: var(--muted);
}
.preview-port .local-only {
  color: var(--warn);
}
.preview-port code {
  user-select: text;
}
.review .actions:first-child {
  color: var(--good);
}
.service {
  padding: 6px 0;
  line-height: 1.7;
}
.project-title > div {
  min-width: 0;
  overflow-wrap: anywhere;
}
.list button {
  background: var(--surface);
  border-radius: var(--radius);
}
.list button:hover {
  background: var(--surface-hover);
}
@media (max-width: 660px) {
  .identity {
    grid-template-columns: 1fr;
    gap: 9px;
  }
  .workspace .body {
    padding: 10px 12px;
  }
  .workspace header,
  .workspace footer {
    padding: 10px 12px;
  }
  .workspace header small {
    display: none;
  }
  .workspace .files {
    gap: 1px;
  }
  .workspace .files button {
    padding: 5px 6px;
    font-size: 12px;
  }
  .configs :deep(.settings-panel) {
    flex-basis: 100%;
  }
}

.workspace {
  width: min(1020px, 96%);
  height: min(840px, 95dvh);
}
.workspace.full {
  height: 100dvh;
  width: 100%;
  max-height: 100dvh;
  border-radius: 0;
}
.body {
  display: flex;
  flex-direction: column;
  min-height: 0;
  flex: 1;
  overflow: auto;
  padding: 14px 20px;
  gap: 10px;
}
.files {
  gap: 4px;
}
.files button {
  padding: 5px 8px;
  font-size: 13px;
}
.review {
  scroll-margin-block: 12px;
  flex-shrink: 0;
  border-top: 1px solid var(--line);
  padding-top: 8px;
}
.service {
  font-size: 13px;
  overflow-wrap: anywhere;
  margin: 4px 0;
}
.options {
  margin: 8px 0;
}
.options input[type="password"] {
  flex: 1;
}
.editor-alert {
  flex: none;
  scroll-margin-block: 12px;
}
.editor-alert .notice {
  flex-wrap: wrap;
  margin: 0;
}
.workspace footer {
  flex-wrap: wrap;
}
.body .error {
  margin-top: 0;
  max-height: 100px;
  overflow: auto;
  flex-shrink: 0;
}
article label {
  margin: 14px 0 0;
}
</style>
