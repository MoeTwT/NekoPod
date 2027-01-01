<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { FolderOpen, Plus, X, RefreshCw } from "@lucide/vue";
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
function add() {
  mounts.value.push({
    Source: available.value.length === 1 ? available.value[0].Path : "",
    Target: "",
    Writable: false,
  });
}
onMounted(load);
</script>
<template>
  <details class="share-folders">
    <summary>
      <FolderOpen /> NAS 共享文件夹{{
        mounts.length ? " · " + mounts.length : ""
      }}
    </summary>
    <div class="bar">
      <small>{{
        loading ? "正在读取授权…" : "可用目录 " + available.length + " 个"
      }}</small>
      <span class="grow" />
      <button
        type="button"
        :disabled="loading"
        title="刷新共享目录"
        @click="load"
      >
        <RefreshCw />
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
    <p v-if="error" class="error" role="alert">{{ error }}</p>
    <p v-else-if="!loading && !grants.length">
      尚未授权目录。请由本机管理员在引擎私有目录的 data/shares.json 中添加授权。
    </p>
    <template v-for="g in grants" :key="g.Path">
      <p v-if="g.Problem" class="error">{{ g.Path }} · {{ g.Problem }}</p>
      <p v-else-if="compose">
        <code>{{ g.Path }}</code> · {{ g.Writable ? "允许读写" : "仅限只读" }}
      </p>
    </template>
    <template v-if="compose">
      <p v-if="available.length">
        在服务的 volumes 下添加只读挂载，例如<br /><code
          >- "{{ available[0].Path }}:/data:ro"</code
        >
      </p>
    </template>
    <template v-else>
      <section v-for="(m, i) in mounts" :key="i">
        <div class="bar">
          <strong>挂载 {{ i + 1 }}</strong
          ><span class="grow" /><button
            type="button"
            :title="'移除挂载 ' + (i + 1)"
            @click="mounts.splice(i, 1)"
          >
            <X />
          </button>
        </div>
        <label
          >NAS 目录<select
            required
            v-model="m.Source"
            @change="m.Writable = false"
          >
            <option value="" disabled>请选择授权目录</option>
            <option
              v-if="m.Source && !available.some((g) => g.Path === m.Source)"
              :value="m.Source"
              disabled
            >
              目录不可用，请重新选择
            </option>
            <option v-for="g in available" :key="g.Path" :value="g.Path">
              {{ g.Path }} · {{ g.Writable ? "允许读写" : "仅限只读" }}
            </option>
          </select></label
        >
        <div class="pair">
          <label
            >挂载到容器<input
              required
              v-model.trim="m.Target"
              placeholder="/data 或 /mnt/media"
          /></label>
          <label
            >访问权限<select v-model="m.Writable">
              <option :value="false">只读</option>
              <option :value="true" :disabled="!writable(m)">读写</option>
            </select></label
          >
        </div>
        <small v-if="!loading && m.Writable && !writable(m)" class="error"
          >此目录没有读写授权，请改为只读或检查授权。</small
        >
      </section>
      <p class="notice" v-if="mounts.some((m) => m.Writable)">
        容器可修改和删除所选目录里的 NAS 文件，请先备份。
      </p>
    </template>
  </details>
</template>
<style scoped>
.share-folders {
  font-size: 13px;
  overflow-wrap: anywhere;
  flex-shrink: 0;
}
summary svg {
  vertical-align: middle;
  margin-right: 4px;
}
.bar {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 8px 0;
}
section {
  border: 1px solid var(--line);
  border-radius: 8px;
  padding: 0 12px;
  margin: 10px 0;
}
select,
input {
  width: 100%;
  min-width: 0;
}
.pair {
  grid-template-columns: minmax(0, 2fr) minmax(0, 1fr);
}
code {
  user-select: all;
}
</style>
