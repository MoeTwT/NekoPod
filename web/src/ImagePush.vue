<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { ArrowUpFromLine, X } from "@lucide/vue";
import { call, type Row } from "./store";
import PullConnection from "./PullConnection.vue";
import ChoiceMenu from "./ChoiceMenu.vue";
import RegistryAccounts from "./RegistryAccounts.vue";

const props = defineProps<{ source: Row }>();
const emit = defineEmits<{ close: []; started: [string] }>();
const dialog = ref<HTMLDialogElement>();
const hosts = ref<string[]>([]),
  revision = ref(""),
  host = ref(""),
  repo = ref(""),
  tag = ref(""),
  proxy = ref("");
const review = ref(false),
  busy = ref(false),
  error = ref(""),
  loaded = ref(false);
const sourceName = computed(() => props.source.Names?.[0] || "未命名镜像");
const destination = computed(() =>
  host.value && repo.value && tag.value
    ? host.value + "/" + repo.value + ":" + tag.value
    : "",
);
onMounted(() => {
  dialog.value?.showModal();
  const path = sourceName.value.split("/").slice(1).join("/").split("@")[0]!;
  const [name, version] = path.split(":");
  repo.value = name || "";
  tag.value = version || "";
  load();
});
watch([host, repo, tag, proxy], () => {
  error.value = "";
});
async function load() {
  busy.value = true;
  error.value = "";
  loaded.value = false;
  try {
    const view = await call({ Action: "registry-accounts" });
    hosts.value = view.Hosts;
    revision.value = view.Revision;
    if (!hosts.value.includes(host.value))
      host.value = hosts.value.length === 1 ? hosts.value[0]! : "";
    loaded.value = true;
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    busy.value = false;
  }
}
function close() {
  if (!busy.value) emit("close");
}
async function submit() {
  if (busy.value || !destination.value || !loaded.value) return;
  error.value = "";
  if (!review.value) {
    if (
      !/^[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*(?:\/[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*)*$/.test(
        repo.value,
      ) ||
      (host.value === "docker.io" && !repo.value.includes("/"))
    ) {
      error.value =
        "请填写镜像路径，如 team/app，使用小写字母且不含仓库地址和标签";
      return;
    }
    if (
      !/^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,127}$/.test(tag.value) ||
      destination.value.length > 256
    ) {
      error.value = "请检查标签格式及完整镜像地址长度";
      return;
    }
    review.value = true;
    return;
  }
  busy.value = true;
  try {
    const result = await call({
      Action: "image-push",
      Target: props.source.Id,
      Registry: host.value,
      Image: repo.value,
      Tag: tag.value,
      Proxy: proxy.value,
      Revision: revision.value,
      Confirm: destination.value,
    });
    emit("started", result.ID);
    emit("close");
  } catch (e) {
    error.value = (e as Error).message;
    review.value = false;
  } finally {
    busy.value = false;
  }
}
</script>
<template>
  <Teleport to="#dialogs">
    <dialog
      ref="dialog"
      aria-label="推送镜像"
      @cancel.prevent="close"
      @keydown.esc.stop.prevent="close"
    >
      <form @submit.prevent="submit" autocomplete="off">
        <header>
          <h2><ArrowUpFromLine />{{ review ? "确认推送" : "推送镜像" }}</h2>
          <span class="grow"></span
          ><button
            type="button"
            title="关闭推送窗口"
            :disabled="busy"
            @click="close"
          >
            <X />
          </button>
        </header>
        <article>
          <small>本地镜像</small>
          <div class="caption">
            {{ sourceName
            }}<small :title="source.Id"> · {{ source.Id.slice(0, 12) }}</small>
          </div>
          <template v-if="review">
            <small>推送至</small>
            <div class="caption destination">{{ destination }}</div>
            <p class="notice">
              上传全部镜像层可能覆盖同名标签。请核对仓库可见范围及镜像中的敏感数据。
            </p>
            <small>取消推送不会撤销已写入仓库的内容。</small>
          </template>
          <template v-else>
            <p v-if="!loaded && busy">正在读取仓库…</p>
            <template v-if="loaded">
              <div class="target">
                <div class="destination-menu" v-if="hosts.length">
                  <span>目标仓库</span
                  ><ChoiceMenu
                    v-model="host"
                    label="目标仓库"
                    placeholder="选择已登录的仓库"
                    :items="hosts.map((h) => ({ value: h, label: h }))"
                  />
                </div>
                <span v-else>请先登录有写入权限的仓库。</span>
                <RegistryAccounts
                  :proxy="proxy"
                  @visible="
                    (open) => {
                      if (!open) load();
                    }
                  "
                />
              </div>
              <template v-if="hosts.length">
                <div class="path">
                  <label
                    >镜像路径<input
                      required
                      v-model.trim="repo"
                      maxlength="255"
                      placeholder="team/app"
                      spellcheck="false" /></label
                  ><label
                    >标签<input
                      required
                      v-model.trim="tag"
                      maxlength="128"
                      placeholder="v1.0"
                      spellcheck="false"
                  /></label>
                </div>
                <PullConnection v-model="proxy" label="推送方式" />
                <small class="hint">推送失败后不重试或切换备用代理。</small>
              </template>
            </template>
          </template>
          <p class="error" v-if="error" role="alert">{{ error }}</p>
        </article>
        <footer>
          <button
            type="button"
            @click="review ? (review = false) : close()"
            :disabled="busy"
          >
            {{ review ? "返回修改" : "取消" }}
          </button>
          <button v-if="!loaded && !busy" type="button" @click="load">
            重试
          </button>
          <button
            v-else
            class="primary"
            :disabled="busy || !destination || !loaded"
          >
            <ArrowUpFromLine />{{
              review ? (busy ? "正在提交…" : "确认推送") : "核对目标"
            }}
          </button>
        </footer>
      </form>
    </dialog>
  </Teleport>
</template>
<style scoped>
dialog {
  padding: 0;
  width: min(520px, 94vw);
  max-height: 94vh;
  border: 1px solid var(--line);
  border-radius: 12px;
  background: var(--bg);
  color: var(--fg);
}
dialog h2 {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
}
dialog h2 svg {
  color: var(--blue);
  width: 18px;
  height: 18px;
}
dialog header > button:last-child {
  padding: 6px;
  border-color: transparent;
  background: transparent;
}
dialog header > button:last-child:hover {
  background: var(--tint);
}
dialog {
  box-shadow: var(--shadow);
}
dialog footer {
  background: var(--nav);
}
dialog::backdrop {
  background: #07122280;
}
form {
  width: 100%;
  max-height: 91vh;
  box-shadow: none;
}
.target,
.path {
  display: grid;
  gap: 10px;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: end;
  margin: 14px 0;
}
.path {
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
}
label {
  margin: 0;
}
input {
  width: 100%;
  min-width: 0;
}
.destination {
  color: var(--blue);
}
.hint {
  display: block;
  margin-top: 6px;
}

.destination-menu {
  display: grid;
  gap: 5px;
  font-size: 13px;
  min-width: 0;
}
.caption {
  padding: 10px 12px;
  border-radius: 8px;
  background: var(--nav);
  margin: 5px 0 14px;
}
.notice {
  margin-bottom: 8px;
}
@media (max-width: 500px) {
  .path {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
