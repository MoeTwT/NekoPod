<script setup lang="ts">
import { computed, onMounted, onBeforeUnmount, ref } from "vue";
import ChoiceMenu from "./ChoiceMenu.vue";
import SettingsPanel from "./SettingsPanel.vue";
import {
  FolderOpen,
  Folder,
  Plus,
  X,
  RefreshCw,
  Check,
  Copy,
} from "@lucide/vue";
import { call, type ShareMount } from "./store";
type Grant = { Path: string; Writable: boolean; Problem: string };
defineProps<{ compose?: boolean }>();
const mounts = defineModel<ShareMount[]>({ default: () => [] });
const grants = ref<Grant[]>([]),
  loading = ref(false),
  error = ref("");
const available = computed(() => grants.value.filter((g) => !g.Problem));
async function load() {
  loading.value = true;
  error.value = "";
  try {
    grants.value = await call({ Action: "share-list" });
  } catch (e) {
    error.value = (e as Error).message;
    grants.value = [];
  } finally {
    loading.value = false;
  }
}
function writable(row: ShareMount) {
  return available.value.some((g) => g.Path === row.Source && g.Writable);
}
function checkMount(input: unknown, m: ShareMount) {
  if (!(input instanceof HTMLInputElement)) return;
  const valid = available.value.some(
    (g) => g.Path === m.Source && (!m.Writable || g.Writable),
  );
  input.setCustomValidity(valid ? "" : "请选择可用的 NAS 目录和访问权限");
}
function add() {
  mounts.value.push({
    Source: available.value.length === 1 ? available.value[0].Path : "",
    Target: "",
    Writable: false,
  });
}
const items = computed(() =>
  available.value.map((g) => ({
    value: g.Path,
    label: g.Path,
    hint: g.Writable ? "读写" : "只读",
  })),
);
const copied = ref(""),
  failed = ref("");
let timer: number;
async function copy(path: string, button: Event) {
  const code = (
    button.currentTarget as HTMLElement
  ).parentElement?.querySelector("code");
  clearTimeout(timer);
  failed.value = copied.value = "";
  try {
    await navigator.clipboard.writeText(path);
  } catch {
    if (!code) return;
    const range = document.createRange();
    range.selectNodeContents(code);
    const selection = window.getSelection();
    selection?.removeAllRanges();
    selection?.addRange(range);
    try {
      if (selection && document.execCommand("copy"))
        selection.removeAllRanges();
      else {
        failed.value = path;
        return;
      }
    } catch {
      failed.value = path;
      return;
    }
  }
  copied.value = path;
  timer = window.setTimeout(() => (copied.value = ""), 1800);
}
onBeforeUnmount(() => clearTimeout(timer));
onMounted(load);
</script>
<template>
  <SettingsPanel
    class="share-folders"
    :class="{ compose }"
    label="NAS 共享文件夹"
    :active="!!mounts.length"
    :status="mounts.length ? mounts.length + ' 项挂载' : ''"
  >
    <template #icon><FolderOpen /></template>
    <div class="bar tools-row">
      <span v-if="!compose">{{ loading ? "正在读取…" : "目录挂载" }}</span>
      <span class="grow" />
      <button
        class="icon"
        type="button"
        :disabled="loading"
        title="刷新共享目录"
        @click="load"
      >
        <RefreshCw :class="{ spin: loading }" />
      </button>
      <button
        v-if="!compose"
        type="button"
        :disabled="loading || !available.length || mounts.length >= 8"
        @click="add"
      >
        <Plus />添加挂载
      </button>
    </div>
    <small v-if="compose && loading && !grants.length">正在读取…</small>
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <small v-else-if="!loading && !grants.length">尚无已授权的挂载目录。</small>
    <div v-if="grants.length" class="paths">
      <template v-for="g in grants" :key="g.Path">
        <p v-if="g.Problem" class="error">{{ g.Path }} · {{ g.Problem }}</p>
        <template v-else-if="compose">
          <div class="path-row">
            <Folder /><code :title="g.Path">{{ g.Path }}</code>
            <span class="permission" :class="{ rw: g.Writable }">{{
              g.Writable ? "读写" : "只读"
            }}</span>
            <button
              type="button"
              :class="['icon', { copied: copied === g.Path }]"
              :title="copied === g.Path ? '已复制' : '复制路径'"
              :aria-label="'复制路径 ' + g.Path"
              @click="copy(g.Path, $event)"
            >
              <Check v-if="copied === g.Path" /><Copy v-else />
            </button>
          </div>
          <small v-if="failed === g.Path" role="alert"
            >自动复制受限，请手动复制选中的路径。</small
          >
        </template>
      </template>
    </div>
    <template v-if="!compose">
      <section v-for="(m, i) in mounts" :key="i">
        <div class="bar">
          <strong>挂载 {{ i + 1 }}</strong
          ><span class="grow" />
          <button
            type="button"
            class="icon"
            :title="'移除挂载 ' + (i + 1)"
            @click="mounts.splice(i, 1)"
          >
            <X />
          </button>
        </div>
        <ChoiceMenu
          :model-value="m.Source"
          :disabled="loading"
          :items="items"
          label="NAS 目录"
          :placeholder="m.Source ? '目录不可用，请重新选择' : '选择已授权目录'"
          @change="
            (v) => {
              if (m.Source !== v) m.Writable = false;
              m.Source = v;
            }
          "
        />
        <div class="pair">
          <label
            >挂载到容器<input
              required
              :ref="(el) => checkMount(el, m)"
              v-model.trim="m.Target"
              placeholder="/data 或 /mnt/media"
          /></label>
          <div class="access">
            访问权限
            <div role="group" aria-label="访问权限">
              <button
                type="button"
                :aria-pressed="!m.Writable"
                @click="m.Writable = false"
              >
                只读
              </button>
              <button
                type="button"
                :disabled="!writable(m)"
                :aria-pressed="m.Writable"
                @click="m.Writable = true"
              >
                读写
              </button>
            </div>
          </div>
        </div>
        <small v-if="!loading && m.Writable && !writable(m)" class="error"
          >此目录未授权写入，请改为只读。</small
        >
      </section>
      <p class="notice" v-if="mounts.some((m) => m.Writable)">
        容器可修改和删除所选目录中的 NAS 文件，请先备份。
      </p>
    </template>
  </SettingsPanel>
</template>
<style scoped>
.share-folders.compose {
  position: relative;
}
.compose .tools-row {
  position: absolute;
  top: 5px;
  right: 38px;
  gap: 0;
  margin: 0;
}
.compose :deep(.settings-body) {
  padding-block: 5px;
}
.compose :deep(summary) > span {
  max-width: calc(100% - 76px);
}

.bar,
.path-row,
.access > div {
  display: flex;
  align-items: center;
  gap: 8px;
}
.bar {
  font-size: 12px;
  font-weight: 500;
  color: var(--muted);
  margin-bottom: 4px;
}
.paths {
  max-height: 180px;
  overflow: auto;
  overscroll-behavior: contain;
}
.path-row {
  gap: 10px;
  padding: 5px 0;
  min-height: 38px;
}
.path-row + .path-row {
  border-top: 1px solid var(--line);
}
.path-row > svg {
  color: var(--blue);
  width: 16px;
}
code {
  user-select: all;
  flex: 1;
  min-width: 0;
  overflow-wrap: anywhere;
  color: var(--fg);
  font:
    13px/1.5 ui-monospace,
    monospace;
}
.permission {
  padding: 2px 7px;
  font-size: 12px;
  white-space: nowrap;
  color: var(--muted);
  background: var(--nav);
  border-radius: 5px;
}
.permission.rw {
  background: var(--tint);
  color: var(--blue);
}
.icon {
  height: 26px;
  width: 26px;
  min-height: 0;
  padding: 4px;
  color: var(--muted);
  background: transparent;
  border-color: transparent;
}
.icon:hover {
  color: var(--blue);
  background: var(--surface-hover, var(--nav));
}
.icon svg {
  width: 15px;
  height: 15px;
}
.icon.copied {
  color: var(--good);
}
section {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 8px 10px 10px;
  margin-top: 10px;
}
.pair {
  grid-template-columns: minmax(0, 1fr) auto;
  margin-top: 9px;
}
.pair label,
.access {
  display: grid;
  align-content: start;
  gap: 5px;
  min-width: 0;
  margin: 0;
}
.pair input {
  width: 100%;
}
.access > div {
  gap: 0;
}
.access button {
  padding: 6px 10px;
  font-size: 13px;
  min-height: 34px;
  border-radius: 6px 0 0 6px;
}
.access button + button {
  margin-left: -1px;
  border-radius: 0 6px 6px 0;
}
.access button[aria-pressed="true"] {
  position: relative;
  z-index: 1;
  color: var(--blue);
  background: var(--tint);
  border-color: var(--blue);
}
.share-folders .error {
  margin: 6px 0;
}
</style>
