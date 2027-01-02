<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref } from "vue";
import {
  ChevronRight,
  Folder,
  FolderOpen,
  HardDrive,
  Search,
  RefreshCw,
  X,
  Check,
  ArrowUp,
  LockKeyhole,
} from "@lucide/vue";
import { call, useEngine } from "./store";
type Choice = {
  Path: string;
  Writable: boolean;
  Problem?: string;
  ProjectOnly?: boolean;
  ComposeFiles?: string[];
};
type Page = {
  Paths: string[];
  More: boolean;
  CanGrant: boolean;
  CanWrite: boolean;
  Problem?: string;
};
const props = defineProps<{ current?: string; choices: Choice[] }>();
const emit = defineEmits<{
  close: [];
  select: [path: string];
  changed: [items: Choice[]];
}>();
const store = useEngine(),
  dialog = ref<HTMLDialogElement>();
const path = ref(""),
  search = ref(""),
  result = ref<Page>(),
  error = ref(""),
  busy = ref(false),
  saving = ref(false),
  write = ref(false),
  revoke = ref(""),
  page = ref(0);
const secure = location.protocol === "https:";
const active = computed(() => props.choices.find((c) => c.Path === path.value));
const parts = computed(() =>
  path.value
    .split("/")
    .slice(2)
    .map((name, i) => ({
      name,
      path: path.value
        .split("/")
        .slice(0, i + 3)
        .join("/"),
    })),
);
const matches = (p: string) =>
  p.toLowerCase().includes(search.value.trim().toLowerCase());
const shortcuts = computed(() =>
  path.value ? [] : props.choices.filter((c) => matches(c.Path)),
);
const shown = computed(() => {
  const paths = result.value?.Paths || [];
  return path.value ? paths : paths.filter(matches);
});
const canSelect = computed(
  () =>
    !!path.value &&
    !busy.value &&
    !saving.value &&
    !error.value &&
    (active.value ? !active.value.Problem : secure && result.value?.CanGrant),
);
const basename = (p: string) => p.split("/").pop();
let seq = 0,
  timer = 0;
async function open(dir: string, filter = "", n = 0) {
  if (saving.value) return;
  clearTimeout(timer);
  const id = ++seq;
  busy.value = true;
  error.value = "";
  revoke.value = "";
  if (dir !== path.value) write.value = false;
  search.value = filter;
  try {
    const r: Page = await call({
      Action: "folder-list",
      Target: dir,
      Filter: filter,
      Page: n,
    });
    if (id !== seq) return;
    result.value = r;
    path.value = dir;
    page.value = n;
    if (!r.CanWrite) write.value = false;
  } catch (e) {
    if (id === seq) {
      error.value = (e as Error).message;
      search.value = "";
    }
  } finally {
    if (id === seq) busy.value = false;
  }
}
function filter() {
  revoke.value = "";
  if (!path.value) return;
  clearTimeout(timer);
  seq++;
  busy.value = true;
  timer = window.setTimeout(() => open(path.value, search.value), 220);
}
async function authorize(remove = false) {
  const target = remove ? revoke.value : path.value;
  if (!secure || !target || busy.value || saving.value) return;
  if (!remove && (!canSelect.value || active.value)) return;
  saving.value = true;
  error.value = "";
  try {
    await call({
      Action: remove ? "folder-revoke" : "folder-grant",
      Target: target,
      Confirm: target,
      Writable: !remove && write.value && !!result.value?.CanWrite,
    });
    const items: Choice[] = await call({ Action: "folder-choices" });
    emit("changed", items);
    if (remove) {
      revoke.value = "";
      if (target === props.current) emit("select", "");
    } else if (items.some((i) => i.Path === target && !i.Problem))
      emit("select", target);
    else throw Error("目录状态已变化，请刷新后重试");
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    saving.value = false;
  }
}
function close() {
  if (!saving.value) emit("close");
}
onMounted(() => {
  dialog.value?.showModal();
  if (store.data?.FolderBrowser) open("");
});
onBeforeUnmount(() => {
  seq++;
  clearTimeout(timer);
  dialog.value?.close();
});
</script>
<template>
  <Teleport to="#dialogs">
    <dialog
      ref="dialog"
      aria-label="选择项目目录"
      @cancel.prevent="close"
      @keydown.esc.prevent.stop="close"
    >
      <header>
        <FolderOpen />
        <h2>选择项目目录</h2>
        <span class="grow" /><button
          type="button"
          title="关闭目录窗口"
          @click="close"
          :disabled="saving"
        >
          <X />
        </button>
      </header>
      <div class="crumbs" :inert="saving">
        <button
          v-if="path"
          type="button"
          title="上一级"
          @click="open(parts.at(-2)?.path || '')"
        >
          <ArrowUp />
        </button>
        <div class="trail">
          <button
            v-if="store.data?.FolderBrowser"
            type="button"
            @click="open('')"
          >
            <HardDrive />{{ path ? "NAS" : "共享文件夹" }}
          </button>
          <template v-for="item in parts" :key="item.path">
            <ChevronRight /><button
              type="button"
              @click="open(item.path)"
              :title="item.path"
            >
              {{ item.name }}
            </button>
          </template>
        </div>
        <label class="find">
          <Search /><input
            type="search"
            aria-label="搜索当前目录"
            placeholder="搜索当前目录"
            v-model="search"
            @input="filter"
            maxlength="80"
          />
        </label>
        <button
          v-if="store.data?.FolderBrowser"
          type="button"
          title="刷新文件夹"
          @click="open(path, search, page)"
          :disabled="busy"
        >
          <RefreshCw />
        </button>
      </div>
      <section v-if="shortcuts.length" class="shortcuts" :inert="saving">
        <h3>快速选择</h3>
        <div class="entry" v-for="c in shortcuts" :key="c.Path">
          <button
            type="button"
            class="row"
            :class="{ current: current === c.Path }"
            :disabled="!!c.Problem"
            @click="emit('select', c.Path)"
          >
            <FolderOpen /><span class="title">{{ c.Path }}</span>
            <small v-if="c.Problem" class="err">{{ c.Problem }}</small>
            <span v-else class="badge">{{ c.Writable ? "读写" : "只读" }}</span>
            <Check v-if="current === c.Path" />
          </button>
          <button
            type="button"
            class="revoke"
            v-if="c.ProjectOnly"
            :disabled="!secure || busy"
            :title="secure ? '撤销项目目录授权' : '请通过 HTTPS 撤销授权'"
            @click="revoke = c.Path"
          >
            撤销
          </button>
        </div>
      </section>
      <div class="entries" :inert="saving" :aria-busy="busy">
        <p class="err" v-if="error" role="alert">{{ error }}</p>
        <p v-if="!store.data?.FolderBrowser" class="hint">
          更新本机管理服务至 0.6.10 后可浏览其他文件夹。
        </p>
        <div class="blank" v-if="busy">正在读取…</div>
        <template v-else>
          <div class="entry" v-for="dir in shown" :key="dir">
            <button
              type="button"
              class="row"
              :class="{ current: current === dir }"
              @click="open(dir)"
              :title="dir"
            >
              <Folder /><span class="title">{{ basename(dir) }}</span>
              <small v-if="!path">{{ dir.split("/")[1] }}</small>
              <Check v-if="current === dir" /><ChevronRight />
            </button>
          </div>
          <div
            class="blank"
            v-if="
              !shown.length &&
              !error &&
              store.data?.FolderBrowser &&
              !(search && shortcuts.length)
            "
          >
            <FolderOpen />{{
              search
                ? "没有匹配的文件夹"
                : path
                  ? "没有子文件夹"
                  : "未找到可浏览的共享文件夹"
            }}
          </div>
          <div class="pager" v-if="path && (page || result?.More)">
            <button :disabled="!page" @click="open(path, search, page - 1)">
              上一页</button
            ><small>{{ page + 1 }}</small
            ><button
              :disabled="!result?.More"
              @click="open(path, search, page + 1)"
            >
              下一页
            </button>
          </div>
        </template>
      </div>
      <div v-if="revoke" class="footnote">
        撤销 {{ revoke }} 的项目授权？已挂载的容器不受影响。
      </div>
      <div v-else-if="path" class="footnote" :inert="saving || busy">
        <div class="location">
          <FolderOpen /><b>{{ path }}</b
          ><span v-if="active && !active.Problem" class="badge">{{
            active.Writable ? "读写" : "只读"
          }}</span>
        </div>
        <p v-if="active?.Problem" class="err">{{ active.Problem }}</p>
        <template v-else-if="!active">
          <small v-if="!result?.CanGrant">{{
            result?.Problem || "请选择共享文件夹下的项目子目录"
          }}</small>
          <small v-else-if="!secure"
            ><LockKeyhole /> 请通过 HTTPS 为新目录授权。</small
          >
          <template v-else>
            <div class="permissions">
              <label
                ><input type="radio" v-model="write" :value="false" />
                只读</label
              ><label
                ><input
                  type="radio"
                  v-model="write"
                  :value="true"
                  :disabled="!result?.CanWrite"
                />
                读写</label
              >
            </div>
            <small id="folder-permission"
              >选择后，所有 NekoPod 管理员均可读取此目录的 Compose 主文件，{{
                write
                  ? "并可通过挂载修改或删除目录内的文件。"
                  : "并以只读方式挂载项目数据。"
              }}</small
            >
          </template>
        </template>
      </div>
      <footer>
        <button :disabled="saving" @click="close">取消</button>
        <button v-if="revoke" :disabled="saving" @click="authorize(true)">
          确认撤销
        </button>
        <button
          type="button"
          class="primary"
          v-else-if="store.data?.FolderBrowser"
          :disabled="!canSelect"
          :aria-describedby="
            !active && secure && result?.CanGrant
              ? 'folder-permission'
              : undefined
          "
          @click="active ? emit('select', path) : authorize()"
        >
          选择此目录
        </button>
      </footer>
    </dialog>
  </Teleport>
</template>
<style scoped>
dialog {
  background: var(--surface, var(--bg));
  color: var(--fg);
  border: 1px solid var(--line);
  border-radius: 14px;
  width: min(620px, 94vw);
  max-height: 94dvh;
  box-shadow: var(--shadow);
  padding: 0;
  overflow: auto;
}
dialog[open] {
  display: flex;
  flex-direction: column;
}
dialog::backdrop {
  background: #06122582;
}
header,
footer,
.crumbs,
.trail,
.row,
.entry,
.location,
.permissions,
.pager,
.find {
  display: flex;
  align-items: center;
  gap: 8px;
}
header,
footer,
.crumbs,
.footnote {
  padding: 12px 18px;
  flex-shrink: 0;
}
header {
  border-bottom: 1px solid var(--line);
  min-height: 54px;
}
header > svg,
.location svg,
.row > svg:first-child {
  color: var(--blue);
}
button {
  font-size: 13px;
}
header button,
.crumbs button,
.row,
.revoke {
  padding: 6px 9px;
  background: transparent;
  border-color: transparent;
}
.row.current {
  background: var(--tint);
  color: var(--blue);
  font-weight: 600;
}
.shortcuts {
  padding: 6px 10px;
  border-bottom: 1px solid var(--line);
  max-height: min(136px, 24dvh);
  overflow: auto;
  flex: none;
}
.shortcuts h3 {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
  margin: 4px 10px;
}
.shortcuts .row {
  padding: 6px 10px;
}
.shortcuts .title {
  font-size: 13px;
}
.shortcuts .entry + .entry {
  border: 0;
}
.find {
  background: var(--bg);
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 0 9px;
  color: var(--muted);
  width: min(155px, 34vw);
  max-width: 100%;
}
.find:focus-within {
  border-color: var(--blue);
}
.find input {
  border: 0;
  background: none;
  outline: 0;
  color: var(--fg);
  padding: 6px 0;
  font-size: 13px;
  width: 100%;
}
.crumbs {
  padding-block: 6px;
  background: var(--nav);
  border-bottom: 1px solid var(--line);
}
.trail {
  min-width: 0;
  flex: 1;
  overflow: auto;
  gap: 1px;
  color: var(--muted);
}
.trail button:last-child {
  color: var(--fg);
  font-weight: 600;
}
.trail svg {
  width: 13px;
}
.entries {
  height: min(296px, 38dvh);
  min-height: 100px;
  overflow: auto;
  padding: 6px 10px;
  overscroll-behavior: contain;
}
.entry + .entry {
  border-top: 1px solid var(--line);
}
.row {
  flex: 1;
  text-align: left;
  justify-content: flex-start;
  gap: 12px;
  padding: 10px;
  white-space: normal;
}
.row:hover {
  background: var(--surface-hover, var(--nav));
}
.row > svg:first-child {
  width: 21px;
  height: 21px;
  fill: var(--tint);
}
.title,
.location b {
  flex: 1;
  overflow-wrap: anywhere;
  min-width: 0;
}
.title {
  font-size: 14px;
}
.badge {
  color: var(--blue);
  background: var(--tint);
  border-radius: 5px;
  padding: 2px 7px;
  font-size: 12px;
}
.blank {
  display: flex;
  align-items: center;
  justify-content: center;
  flex-direction: column;
  gap: 9px;
  height: 100%;
  font-size: 13px;
  color: var(--muted);
}
.blank svg {
  width: 28px;
  height: 28px;
}
.err,
.revoke {
  color: var(--danger, #db6060);
}
.err,
.hint {
  padding: 6px 12px;
  overflow-wrap: anywhere;
}
.footnote {
  border-top: 1px solid var(--line);
  font-size: 13px;
  overflow-wrap: anywhere;
}
.footnote small {
  display: block;
  margin-top: 6px;
}
.footnote small svg {
  vertical-align: middle;
  width: 14px;
}
.permissions {
  gap: 18px;
  margin-top: 8px;
}
.permissions input {
  margin: 0;
  accent-color: var(--blue);
}
.permissions label {
  display: flex;
  align-items: center;
  gap: 4px;
}
.pager {
  justify-content: center;
}
footer {
  border-top: 1px solid var(--line);
  justify-content: flex-end;
}
@media (max-height: 500px) {
  .entries {
    flex: none;
    height: 135px;
  }
}
</style>
