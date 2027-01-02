<script setup lang="ts">
import { computed, nextTick, ref, watch, onBeforeUnmount } from "vue";
import { Network, Search, Trash2, X, RefreshCw, Boxes } from "@lucide/vue";
import { useEngine, call, containerState, type Row } from "./store";
defineEmits<{ remove: [row: Row] }>();
const store = useEngine(),
  term = ref(""),
  memberTerm = ref(""),
  dialog = ref<HTMLDialogElement>(),
  active = ref<Row>();
type Member = { Id: string; Connected: boolean; Reason: string };
const members = ref<Member[]>([]),
  selected = ref<string[]>([]),
  disconnect = ref(false),
  loading = ref(false),
  saving = ref(false),
  error = ref(""),
  result = ref("");
const networks = computed(() =>
  (store.data?.Networks || []).filter((n) =>
    [
      n.Name,
      n.Driver,
      ...(n.Subnets || []).flatMap((s) => [s.Subnet, s.Gateway]),
    ]
      .join(" ")
      .toLowerCase()
      .includes(term.value.trim().toLowerCase()),
  ),
);
function count(n: Row) {
  return (
    store.data?.Containers?.filter((c) => c.Networks?.includes(n.Name))
      .length || 0
  );
}
const candidates = computed(() => {
  const containers = new Map(store.data?.Containers?.map((c) => [c.Id, c]));
  return members.value
    .filter((m) => m.Connected === disconnect.value)
    .map((m) => {
      const c = containers.get(m.Id);
      return {
        ...m,
        name: c?.Names?.join(", ") || c?.Name || m.Id.slice(0, 12),
        state: c?.State,
        owner: c?.Owner,
        image: c?.Image,
        Reason: c ? m.Reason : "容器已变化，请刷新",
      };
    });
});
const visible = computed(() =>
  candidates.value.filter((c) =>
    [c.name, c.Id, c.image]
      .join(" ")
      .toLowerCase()
      .includes(memberTerm.value.trim().toLowerCase()),
  ),
);
const projectSelected = computed(() =>
  candidates.value.some((c) => c.owner && selected.value.includes(c.Id)),
);
const stale = computed(
  () =>
    !store.data?.Networks?.some(
      (n) =>
        n.Id === active.value?.Id &&
        n.Name === active.value?.Name &&
        n.Editable,
    ),
);
let request: AbortController | undefined;
watch(disconnect, () => {
  selected.value = [];
  memberTerm.value = "";
  result.value = "";
});
async function load() {
  const n = active.value;
  if (!n) return;
  request?.abort();
  const controller = (request = new AbortController());
  loading.value = true;
  selected.value = [];
  members.value = [];
  try {
    const list = await call(
      { Action: "network-members", Target: n.Name, Revision: n.Id },
      controller.signal,
    );
    if (!controller.signal.aborted) members.value = list || [];
  } catch (e) {
    if (!controller.signal.aborted) error.value = (e as Error).message;
  } finally {
    if (!controller.signal.aborted) loading.value = false;
  }
}
async function manage(n: Row) {
  active.value = n;
  disconnect.value = false;
  error.value = result.value = memberTerm.value = "";
  await nextTick();
  dialog.value?.showModal();
  await load();
}
function close() {
  if (saving.value) return;
  request?.abort();
  dialog.value?.close();
  active.value = undefined;
}
onBeforeUnmount(() => request?.abort());
async function submit() {
  const n = active.value;
  if (
    !n ||
    saving.value ||
    loading.value ||
    !selected.value.length ||
    stale.value
  )
    return;
  saving.value = true;
  error.value = result.value = "";
  try {
    const r = await call({
      Action: disconnect.value ? "network-disconnect" : "network-connect",
      Target: n.Name,
      Revision: n.Id,
      Targets: [...selected.value],
    });
    result.value =
      "已" + (disconnect.value ? "断开" : "加入") + " " + r.Changed + " 个容器";
  } catch (e) {
    error.value = (e as Error).message;
  } finally {
    await store.refresh();
    await load();
    saving.value = false;
  }
}
</script>
<template>
  <section class="resource-panel">
    <div class="tools resource-tools">
      <h2>
        网络 <small>{{ networks.length }}</small>
      </h2>
      <span class="grow" />
      <label class="search"
        ><Search /><input
          type="search"
          v-model="term"
          aria-label="搜索网络"
          placeholder="搜索网络、子网或网关"
      /></label>
    </div>
    <div v-if="networks.length" class="table resource-table">
      <table aria-label="网络列表">
        <thead>
          <tr>
            <th>名称</th>
            <th>子网</th>
            <th>网关</th>
            <th>容器</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="n in networks" :key="n.Id || n.Name">
            <td>
              <div class="identity">
                <Network />
                <div>
                  <strong :title="n.Name">{{ n.Name }}</strong><small
                    >{{ n.Driver }}
                    {{
                      n.Owner ? " · 项目网络" : !n.Editable ? " · 受保护" : ""
                    }}</small
                  >
                </div>
              </div>
            </td>
            <td>
              <div class="ip" v-for="s in n.Subnets" :key="s.Subnet">
                <small>{{
                  s.Subnet.includes(":") ? "IPv6" : "IPv4"
                }}</small><code>{{ s.Subnet }}</code>
              </div>
              <span v-if="!n.Subnets?.length">—</span>
            </td>
            <td>
              <div class="ip" v-for="s in n.Subnets" :key="s.Subnet">
                <code>{{ s.Gateway || "—" }}</code>
              </div>
              <span v-if="!n.Subnets?.length">—</span>
            </td>
            <td>{{ count(n) }}</td>
            <td>
              <div v-if="n.Editable" class="ops">
                <button @click="manage(n)"><Boxes />管理容器</button
                ><button
                  title="删除网络"
                  :disabled="count(n) > 0"
                  @click="$emit('remove', n)"
                >
                  <Trash2 />
                </button>
              </div>
              <span v-else class="locked">—</span>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="empty">
      <Network />
      <h2>{{ term ? "没有匹配的网络" : "暂无网络" }}</h2>
    </div>
  </section>
  <dialog ref="dialog" aria-label="管理网络容器" @cancel.prevent="close">
    <form v-if="active" @submit.prevent="submit">
      <header>
        <Network />
        <h2 :title="active.Name">{{ active.Name }}</h2>
        <span class="grow" /><button
          type="button"
          title="关闭"
          @click="close"
          :disabled="saving"
        >
          <X />
        </button>
      </header>
      <div class="tools resource-tools">
        <div class="state-filter">
          <button
            v-for="(title, i) in ['加入容器', '断开连接']"
            type="button"
            :key="title"
            :disabled="saving"
            :aria-pressed="disconnect === !!i"
            @click="disconnect = !!i"
          >
            {{ title }}
          </button>
        </div>
        <span class="grow" />
        <label class="search"
          ><Search /><input
            type="search"
            aria-label="搜索容器"
            v-model="memberTerm"
            placeholder="搜索容器或镜像"
        /></label>
        <button
          type="button"
          title="刷新容器"
          :disabled="loading || saving"
          @click="
            error = result = '';
            load();
          "
        >
          <RefreshCw :class="{ spin: loading }" />
        </button>
      </div>
      <div class="members">
        <p v-if="stale" role="alert" class="error">
          网络已变化，请关闭后重新打开。
        </p>
        <p v-else-if="loading">正在获取容器…</p>
        <template v-else>
          <label v-for="m in visible" :key="m.Id" class="member">
            <input
              type="checkbox"
              v-model="selected"
              :value="m.Id"
              :aria-label="m.name"
              :disabled="
                saving ||
                !!m.Reason ||
                (selected.length >= 32 && !selected.includes(m.Id))
              "
            />
            <span
              ><b>{{ m.name }}</b
              ><small>{{ m.image }}</small></span
            >
            <small>{{ m.Reason || containerState(m.state) }}</small>
          </label>
          <p v-if="!visible.length && !error">
            {{
              memberTerm
                ? "没有匹配的容器"
                : disconnect
                  ? "还没有连接的容器"
                  : "没有可加入的容器"
            }}
          </p>
        </template>
      </div>
      <div v-if="projectSelected && !disconnect" class="notice">
        项目重新部署后，需要重新加入此网络。
      </div>
      <div v-if="selected.length && disconnect" class="notice">
        断开后，所选容器将无法再通过此网络通信。
      </div>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p v-if="result" class="success" role="status">{{ result }}</p>
      <footer>
        <small>已选 {{ selected.length }} / 32</small
        ><span class="grow" /><button
          type="button"
          @click="close"
          :disabled="saving"
        >
          关闭</button
        ><button
          type="submit"
          :disabled="stale || saving || loading || !selected.length"
          class="primary"
          :class="{ destructive: disconnect }"
        >
          {{ saving ? "处理中…" : disconnect ? "断开网络" : "加入网络" }}
        </button>
      </footer>
    </form>
  </dialog>
</template>
<style scoped>
table {
  min-width: 735px;
  table-layout: auto;
}
th:nth-last-child(2) {
  width: 60px;
}
th:last-child {
  width: 164px;
  text-align: right;
  padding-right: 20px;
}
.identity,
.ip,
.member {
  display: flex;
  align-items: center;
  gap: 10px;
}
.identity svg {
  color: var(--blue);
}
.identity strong {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: clamp(145px, 18vw, 340px);
}
.ip {
  font-size: 12px;
  min-height: 23px;
}
.ip small {
  margin: 0;
  font-size: 11px;
}
.locked {
  float: right;
  margin-right: 10px;
  color: var(--muted);
}
dialog {
  padding: 0;
  border: 1px solid var(--line);
  background: var(--surface);
  color: var(--fg);
  border-radius: 12px;
  width: min(94vw, 650px);
  max-height: 94dvh;
  box-shadow: var(--shadow);
}
dialog::backdrop {
  background: #07122280;
}
form {
  width: 100%;
  max-height: 91dvh;
  box-shadow: none;
}
header h2 {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
header button {
  padding: 5px;
  border: none;
}
.members {
  min-height: min(175px, 25dvh);
  height: min(340px, 42dvh);
  overflow: auto;
  border-block: 1px solid var(--line);
}
.member {
  padding: 10px 20px;
  gap: 14px;
  margin: 0;
  cursor: pointer;
  border-bottom: 1px solid var(--line);
}
.member:hover {
  background: var(--surface-hover);
}
.member:has(input:checked) {
  background: var(--tint);
}
.member:has(input:disabled) {
  cursor: default;
  color: var(--muted);
}
.member span {
  min-width: 0;
  flex: 1;
}
.member b,
.member span small {
  display: block;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.member > small {
  max-width: 46%;
}
.members p {
  text-align: center;
  padding: 48px 10px;
  color: var(--muted);
}
form > .error,
form > .notice,
form > .success {
  margin: 8px 16px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.success {
  color: var(--good);
}
footer {
  border-top: 0;
}
@media (max-width: 550px) {
  .search {
    flex: 1;
    min-width: 115px;
  }
  .search input {
    width: 100%;
  }
  .state-filter {
    width: 100%;
  }
  .member {
    padding-inline: 12px;
  }
}
</style>
