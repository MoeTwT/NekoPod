<script setup lang="ts">
import {
  computed,
  nextTick,
  onBeforeUnmount,
  onMounted,
  ref,
  useId,
  watch,
} from "vue";
import { Check, ChevronDown, LoaderCircle, X } from "@lucide/vue";
import { call, useEngine } from "./store";

type Tag = {
  Name: string;
  Digest?: string;
  Size?: number;
  Platforms?: string[];
};
const props = defineProps<{
  host: string;
  repo: string;
  isPrivate: boolean;
  proxy: string;
  transferBusy?: boolean;
  download: (image: string) => Promise<void>;
}>();
const emit = defineEmits<{ close: [] }>();
const store = useEngine();
const dialog = ref<HTMLDialogElement>();
const field = ref<HTMLInputElement>();
const list = ref<HTMLElement>();
const id = useId();
const value = ref("latest"),
  expanded = ref(false),
  filter = ref(""),
  active = ref(-1);
const tags = ref<Tag[]>([]),
  loading = ref(false),
  more = ref(false),
  tagError = ref("");
const detail = ref<Tag>(),
  inspecting = ref(false),
  pinned = ref(false);
const submitting = ref(false),
  error = ref("");
const reference = computed(() => props.host + "/" + props.repo);
const tag = computed(() => value.value.trim());
const valid = computed(() =>
  /^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$/.test(tag.value),
);
const visible = computed(() =>
  tags.value.filter((t) => t.Name.toLowerCase().includes(filter.value)),
);
const selected = computed(
  () => detail.value || tags.value.find((t) => t.Name === tag.value),
);
const arch = computed(() =>
  store.data?.Info.Host.Arch === "x86_64"
    ? "amd64"
    : store.data?.Info.Host.Arch,
);
const platforms = computed(() => selected.value?.Platforms || []);
const incompatible = computed(
  () =>
    platforms.value.length &&
    arch.value &&
    !platforms.value.some((p) => p.split("/")[0] === arch.value),
);
const disabled = computed(
  () =>
    !valid.value ||
    (pinned.value && !selected.value?.Digest) ||
    submitting.value ||
    props.transferBusy,
);

let page = 1,
  cursor = "";
const cursors = new Set<string>();
let listing: AbortController | undefined, manifest: AbortController | undefined;
async function load() {
  if (loading.value) return;
  loading.value = true;
  tagError.value = "";
  const request = new AbortController();
  listing = request;
  try {
    const data: { Tags: Tag[]; More?: boolean; Next?: string } = await call(
      {
        ...(props.isPrivate
          ? { Action: "registry-private-tags", Cursor: cursor }
          : { Action: "registry-tags", Page: page }),
        Registry: props.host,
        Target: props.repo,
        Proxy: props.proxy,
      },
      request.signal,
    );
    if (request.signal.aborted) return;
    const known = new Set(tags.value.map((t) => t.Name));
    for (const item of data.Tags) {
      if (known.has(item.Name)) continue;
      known.add(item.Name);
      tags.value.push(item);
    }
    page++;
    cursor = data.Next || "";
    more.value = props.isPrivate
      ? !!cursor && !cursors.has(cursor)
      : !!data.More;
    cursors.add(cursor);
  } catch (e) {
    if (!request.signal.aborted) tagError.value = (e as Error).message;
  } finally {
    if (!request.signal.aborted) loading.value = false;
  }
}

async function inspect() {
  if (!valid.value || inspecting.value || submitting.value) return;
  const request = new AbortController();
  manifest = request;
  inspecting.value = true;
  error.value = "";
  try {
    const data: Tag = await call(
      {
        Action: "registry-manifest",
        Registry: props.host,
        Target: props.repo,
        Tag: tag.value,
        Proxy: props.proxy,
      },
      request.signal,
    );
    if (!request.signal.aborted) detail.value = data;
  } catch (e) {
    if (!request.signal.aborted) error.value = (e as Error).message;
  } finally {
    if (!request.signal.aborted) inspecting.value = false;
  }
}
watch(tag, () => {
  manifest?.abort();
  inspecting.value = pinned.value = false;
  detail.value = undefined;
  error.value = "";
});
onMounted(() => {
  dialog.value?.showModal();
  field.value?.select();
  load();
});
onBeforeUnmount(() => {
  listing?.abort();
  manifest?.abort();
  dialog.value?.close();
});
function close() {
  if (submitting.value) return;
  dialog.value?.close();
  emit("close");
}
function show(query = "") {
  if (submitting.value) return;
  active.value = -1;
  expanded.value = true;
  filter.value = query.toLowerCase().trim();
  if (list.value) list.value.scrollTop = 0;
}
function hide() {
  active.value = -1;
  expanded.value = false;
}
function choose(item: Tag) {
  if (submitting.value) return;
  value.value = item.Name;
  hide();
  field.value?.focus();
}
function keydown(e: KeyboardEvent) {
  if (e.isComposing || submitting.value) return;
  if (e.key === "Escape" && expanded.value) {
    e.preventDefault();
    hide();
  } else if (e.key === "Enter" && expanded.value && active.value >= 0) {
    e.preventDefault();
    choose(visible.value[active.value]);
  } else if (e.key === "ArrowUp" || e.key === "ArrowDown") {
    e.preventDefault();
    if (!expanded.value) show();
    const n = visible.value.length;
    if (!n) return;
    const up = e.key === "ArrowUp";
    active.value =
      active.value < 0
        ? up
          ? n - 1
          : 0
        : (active.value + (up ? -1 : 1) + n) % n;
    nextTick(() =>
      list.value
        ?.querySelectorAll('[role="option"]')
        [active.value]?.scrollIntoView({ block: "nearest" }),
    );
  }
}
async function submit() {
  if (disabled.value) return;
  submitting.value = true;
  hide();
  error.value = "";
  manifest?.abort();
  inspecting.value = false;
  try {
    const suffix = pinned.value
      ? "@" + selected.value!.Digest
      : ":" + tag.value;
    await props.download(reference.value + suffix);
    emit("close");
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    submitting.value = false;
  }
}
</script>
<template>
  <dialog
    ref="dialog"
    aria-label="选择标签"
    @cancel.prevent="close"
    @keydown.esc.stop
  >
    <form @submit.prevent="submit" @click="hide" autocomplete="off">
      <header>
        <h2 class="grow">选择标签</h2>
        <button
          type="button"
          title="关闭"
          :disabled="submitting"
          @click="close"
        >
          <X />
        </button>
      </header>
      <article>
        <div class="image">{{ reference }}</div>
        <!-- Closing on blur moves the footer between pointerdown and click. -->
        <div class="picker" @click.stop>
          <div class="field">
            <input
              ref="field"
              autofocus
              role="combobox"
              aria-label="镜像标签"
              aria-autocomplete="list"
              :aria-expanded="expanded"
              :aria-controls="id"
              :aria-activedescendant="
                active >= 0 ? id + '-' + active : undefined
              "
              v-model="value"
              :disabled="submitting"
              placeholder="选择或输入标签"
              maxlength="128"
              spellcheck="false"
              @keydown="keydown"
              @input="show(($event.target as HTMLInputElement).value)"
              @click="!expanded && show()"
            />
            <button
              type="button"
              :aria-label="expanded ? '收起标签' : '展开标签'"
              :disabled="submitting"
              @mousedown.prevent
              @click="
                expanded ? hide() : show();
                field?.focus();
              "
            >
              <ChevronDown />
            </button>
          </div>
          <div
            v-if="expanded && (tags.length || more || (!loading && !tagError))"
            class="dropdown"
          >
            <div ref="list" :id="id" role="listbox" aria-label="可用标签">
              <button
                type="button"
                role="option"
                tabindex="-1"
                v-for="(item, index) in visible"
                :key="item.Name"
                :id="id + '-' + index"
                :aria-selected="item.Name === tag"
                :aria-label="item.Name"
                :class="{ active: active === index }"
                @mousedown.prevent
                @click="choose(item)"
              >
                <span>{{ item.Name }}</span>
                <small v-if="item.Size"
                  >{{ (item.Size / 1048576).toFixed(1) }} MiB</small
                >
                <Check v-if="item.Name === tag" />
              </button>
            </div>
            <small v-if="!loading && !tagError && !visible.length">{{
              tags.length
                ? "已加载的标签中没有匹配项，可直接输入"
                : "未列出标签，可直接输入"
            }}</small>
            <button
              type="button"
              v-if="more && !loading && !tagError"
              class="more"
              @mousedown.prevent
              @click="load"
            >
              加载更多标签
            </button>
          </div>
        </div>
        <div v-if="loading" role="status" class="hint">
          <LoaderCircle class="spin" />正在读取标签…
        </div>
        <div v-else-if="tagError" class="hint" role="alert">
          <span :title="tagError">无法读取标签，可直接输入</span>
          <button type="button" :disabled="submitting" @click="load">
            重试
          </button>
        </div>
        <small v-if="tag && !valid" class="error"
          >标签仅支持字母、数字、下划线、点和短横线，不能以点或短横线开头。</small
        >
        <div v-if="selected?.Size || platforms.length" class="hint">
          <span v-if="selected?.Size"
            >{{ (selected.Size / 1048576).toFixed(1) }} MiB</span
          >
          <span v-if="platforms.length">{{ platforms.join(" · ") }}</span>
        </div>
        <small v-if="incompatible" class="warn"
          >未列出本机 {{ arch }} 平台</small
        >
        <label v-if="selected?.Digest" class="check"
          ><input
            type="checkbox"
            v-model="pinned"
            :disabled="submitting"
          />按摘要拉取</label
        >
        <code v-if="selected?.Digest && (pinned || isPrivate)">{{
          selected.Digest
        }}</code>
        <button
          v-if="isPrivate && !selected?.Digest"
          type="button"
          class="details"
          :disabled="!valid || inspecting || submitting"
          @click="inspect"
        >
          <LoaderCircle v-if="inspecting" class="spin" />查看摘要
        </button>
        <div v-if="error" class="error" role="alert">{{ error }}</div>
      </article>
      <footer>
        <button type="button" :disabled="submitting" @click="close">
          取消
        </button>
        <button class="primary" :disabled="disabled">
          <LoaderCircle v-if="submitting" class="spin" />下载
        </button>
      </footer>
    </form>
  </dialog>
</template>
<style scoped>
dialog {
  /* Keep the input under the pointer while tag pages and metadata arrive. */
  --top: clamp(3dvh, 50dvh - 210px, 32dvh);
  margin: var(--top) auto auto;
  padding: 0;
  width: min(94vw, 460px);
  max-height: 94dvh;
  color: var(--fg);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 12px;
  box-shadow: var(--shadow);
}
dialog::backdrop {
  background: #07122280;
}
form {
  width: 100%;
  max-height: calc(96dvh - var(--top));
  box-shadow: none;
}
header button,
.field button,
.dropdown button,
.hint button,
.details {
  border: 0;
  background: transparent;
  padding: 5px;
}
header button,
.field button {
  color: var(--muted);
}
article {
  min-height: 0;
}
.image {
  font-weight: 550;
  overflow-wrap: anywhere;
  margin-bottom: 11px;
}
.field {
  position: relative;
}
.field input {
  width: 100%;
  padding: 8px 38px 8px 11px;
}
.field button {
  position: absolute;
  right: 4px;
  top: 50%;
  transform: translateY(-50%);
}
input[aria-expanded="true"] + button svg {
  transform: rotate(180deg);
}
.dropdown {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 4px;
  margin-top: 5px;
  background: var(--bg);
}
[role="listbox"] {
  max-height: min(26dvh, 205px);
  overflow: auto;
  overscroll-behavior: contain;
}
.dropdown button {
  text-align: left;
  width: 100%;
  padding: 7px 10px;
  font-size: 13px;
  white-space: normal;
  gap: 6px;
  min-height: 33px;
}
.dropdown button span {
  flex: 1;
  overflow-wrap: anywhere;
}
.dropdown button[aria-selected="true"] {
  color: var(--blue);
  font-weight: 600;
}
.dropdown button:is(:hover, .active) {
  background: var(--tint);
}
.dropdown > small {
  display: block;
  padding: 8px;
}
.dropdown .more {
  color: var(--blue);
  font-weight: 500;
}
.hint,
.check {
  display: flex;
  align-items: center;
  gap: 6px;
  margin: 10px 0 0;
  font-size: 13px;
}
.hint {
  color: var(--muted);
}
.hint span {
  overflow-wrap: anywhere;
}
.hint button,
.details {
  color: var(--blue);
  font-size: 13px;
  padding: 0 4px;
}
.details {
  margin-top: 10px;
  padding: 0;
}
.check input {
  margin: 0;
  width: 15px;
  height: 15px;
}
.warn {
  color: var(--warn);
}
.error,
.warn,
code {
  display: block;
  overflow-wrap: anywhere;
  margin-top: 7px;
}
code {
  font-size: 12px;
  color: var(--muted);
  user-select: all;
}
footer button {
  min-width: 78px;
}
</style>
