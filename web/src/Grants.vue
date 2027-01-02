<script setup lang="ts">
import { packageRequest } from "./session";
import { checkAccess } from "./store";
import { onMounted, onUnmounted, ref } from "vue";
import {
  KeyRound,
  Copy,
  ShieldCheck,
  Monitor,
  RefreshCw,
  Plug,
  Clock3,
  Check,
  KeySquare,
} from "@lucide/vue";
interface Grant {
  ID: string;
  Name: string;
  Expires: number;
}
const grants = ref<Grant[]>([]),
  name = ref(""),
  hours = ref(24),
  secret = ref(""),
  pending = ref(false),
  problem = ref(""),
  ask = ref(""),
  copied = ref(false);
const origin = location.origin;
const durations = [
  { label: "1 小时", value: 1 },
  { label: "1 天", value: 24 },
  { label: "7 天", value: 168 },
  { label: "30 天", value: 720 },
];
const now = ref(Date.now());
let clock: number;
let timer: number;
function hide() {
  secret.value = "";
  copied.value = false;
  clearTimeout(timer);
}
async function request(body: object) {
  const res = await packageRequest("grants", body);
  checkAccess(res.status);
  if (!res.ok)
    throw new Error(
      res.status === 422
        ? "无法创建授权，请检查名称和授权数量"
        : "授权请求失败，请检查 DSM 管理员会话",
    );
  return res.json();
}
async function change(Action = "list", ID = "") {
  if (pending.value) return;
  hide();
  problem.value = "";
  ask.value = "";
  pending.value = true;
  try {
    if (Action === "issue") {
      const { token } = await request({
        Action,
        Name: name.value,
        Hours: hours.value,
      });
      secret.value = token;
      timer = window.setTimeout(hide, 90000);
      name.value = "";
    } else if (Action === "revoke") await request({ Action, ID });
    grants.value = await request({ Action: "list" });
  } catch (e) {
    problem.value = (e as Error).message;
  } finally {
    pending.value = false;
  }
}
async function copy() {
  try {
    await navigator.clipboard.writeText(secret.value);
    copied.value = true;
  } catch {
    problem.value = "请手动复制密钥";
  }
}
onMounted(() => {
  change();
  clock = window.setInterval(() => {
    now.value = Date.now();
  }, 30000);
  document.addEventListener("visibilitychange", hide);
});
onUnmounted(() => {
  hide();
  clearInterval(clock);
  document.removeEventListener("visibilitychange", hide);
});
</script>
<template>
  <section class="grants">
    <section class="panel">
      <div class="intro">
        <span class="symbol"><ShieldCheck /></span>
        <div>
          <h2>只读 MCP 授权</h2>
          <p>
            客户端只能查看引擎版本、安全能力和资源数量，无法获取容器名称、日志或环境变量。
          </p>
        </div>
      </div>
      <div class="grantline">
        <label
          >客户端名称<input
            v-model.trim="name"
            placeholder="输入客户端名称"
            maxlength="48"
        /></label>
        <div class="period">
          <span>有效期</span>
          <div class="durations" role="group" aria-label="有效期">
            <button
              v-for="period in durations"
              :key="period.value"
              type="button"
              :aria-pressed="hours === period.value"
              @click="hours = period.value"
            >
              {{ period.label }}
            </button>
          </div>
        </div>
        <button
          class="primary"
          :disabled="pending || !name || !!secret"
          @click="change('issue')"
        >
          <KeyRound />新建授权
        </button>
      </div>
      <section v-if="secret" class="token">
        <strong><Clock3 />密钥仅显示一次，90 秒后隐藏</strong>
        <p>请保存到本机私有密钥文件。</p>
        <code>{{ secret }}</code>
        <div class="row">
          <button @click="copy">
            <Check v-if="copied" /><Copy v-else />{{
              copied ? "已复制" : "复制密钥"
            }}
          </button>
          <button @click="hide">已保存，隐藏</button>
        </div>
      </section>
      <div v-if="problem" class="error" role="alert">{{ problem }}</div>
    </section>
    <section class="panel clients">
      <div class="row">
        <h2>已授权客户端</h2>
        <small v-if="grants.length">{{ grants.length }}</small>
        <span class="grow" />
        <button
          title="刷新授权列表"
          :disabled="pending || !!secret"
          @click="change()"
        >
          <RefreshCw :class="{ spin: pending }" />
        </button>
      </div>
      <div v-if="grants.length" class="list">
        <div v-for="g in grants" :key="g.ID" class="client">
          <Monitor />
          <strong :title="g.Name">{{ g.Name }}</strong>
          <span class="expiry" :class="{ expired: g.Expires * 1000 <= now }"
            >{{ g.Expires * 1000 <= now ? "已过期" : "到期时间" }} ·
            {{ new Date(g.Expires * 1000).toLocaleString() }}</span
          >
          <div class="row" v-if="ask === g.ID">
            <button
              class="revoke"
              @click="change('revoke', g.ID)"
              :disabled="pending || !!secret"
            >
              确认撤销
            </button>
            <button @click="ask = ''">取消</button>
          </div>
          <button v-else @click="ask = g.ID" :disabled="pending || !!secret">
            撤销
          </button>
        </div>
      </div>
      <div v-else class="noClients" role="status">
        <KeySquare />
        <span>{{
          pending
            ? "正在读取授权…"
            : problem
              ? "暂无可显示的授权"
              : "暂无授权，MCP 访问已关闭"
        }}</span>
      </div>
    </section>
    <div class="setup">
      <Plug />
      <div>
        <strong>连接 AI 客户端</strong>
        <p>
          在客户端通过 stdio 启动 <code>nekopod-mcp</code>。DSM
          地址须与证书域名匹配。
        </p>
        <code>{{ origin }}</code>
      </div>
    </div>
  </section>
</template>
<style scoped>
.grants {
  display: grid;
  gap: 16px;
  padding: 18px 0;
  container-type: inline-size;
}
.panel {
  border: 1px solid var(--line);
  background: var(--surface, var(--bg));
  border-radius: var(--radius, 12px);
  padding: 20px;
  min-width: 0;
}
.intro,
.row,
.setup,
.token strong {
  display: flex;
  gap: 10px;
  align-items: center;
}
.intro,
.setup {
  align-items: flex-start;
  gap: 14px;
}
.symbol {
  display: grid;
  place-items: center;
  flex: none;
  width: 40px;
  height: 40px;
  border-radius: 11px;
  color: var(--blue);
  background: var(--tint);
}
.symbol svg {
  width: 22px;
  height: 22px;
}
.grants h2 {
  font-size: 15px;
}
.grants p,
.setup,
.expiry {
  font-size: 13px;
  color: var(--muted);
  line-height: 1.65;
}
.grants p {
  margin: 4px 0 0;
}
.grantline {
  display: grid;
  grid-template-columns: minmax(155px, 1fr) auto auto;
  align-items: end;
  gap: 16px;
  padding-top: 18px;
}
.grantline label,
.period {
  display: grid;
  gap: 6px;
  font-size: 13px;
}
.grantline input,
.grantline .primary {
  height: 36px;
}
.durations {
  display: flex;
  gap: 2px;
  padding: 3px;
  width: fit-content;
  max-width: 100%;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--nav);
}
.durations button {
  padding: 2px 12px;
  flex: 1;
  min-height: 28px;
  line-height: 20px;
  background: transparent;
  border: 0;
  font-size: 13px;
  color: var(--muted);
}
.durations button:hover {
  color: var(--blue);
}
.durations button[aria-pressed="true"] {
  background: var(--tint);
  color: var(--blue);
  font-weight: 600;
}
.token {
  background: var(--warnbg);
  color: var(--warn);
  font-size: 13px;
  border-radius: 9px;
  margin-top: 16px;
  padding: 14px;
}
.token p {
  color: inherit;
}
.token code,
.setup code {
  overflow-wrap: anywhere;
  user-select: all;
}
.token code {
  display: block;
  background: var(--bg);
  color: var(--fg);
  padding: 10px 12px;
  margin: 10px 0;
  border-radius: 6px;
}
.clients {
  padding: 0;
  overflow: hidden;
}
.clients > .row {
  padding: 12px 18px;
  border-bottom: 1px solid var(--line);
}
.clients .row small {
  padding: 1px 7px;
  border-radius: 6px;
  background: var(--nav);
  font-variant-numeric: tabular-nums;
}
.clients button,
.token button {
  font-size: 13px;
  padding: 6px 10px;
}
.clients > .row button {
  padding: 6px;
}
.client {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr) auto auto;
  gap: 12px;
  align-items: center;
  padding: 12px 18px;
}
.client + .client {
  border-top: 1px solid var(--line);
}
.client:hover {
  background: var(--surface-hover, var(--nav));
}
.client > svg,
.setup > svg {
  color: var(--blue);
}
.client strong {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.expired,
.revoke {
  color: var(--warn);
}
.noClients {
  display: grid;
  justify-items: center;
  color: var(--muted);
  gap: 10px;
  font-size: 13px;
  padding: 32px 12px;
  text-align: center;
}
.noClients svg {
  height: 26px;
  width: 26px;
}
.setup {
  padding: 4px;
  overflow-wrap: anywhere;
  gap: 9px;
}
.setup strong,
.setup code {
  color: var(--fg);
}
.setup > svg {
  margin-top: 2px;
}
.setup p {
  margin: 2px 0;
}
@container (max-width:650px) {
  .grantline {
    grid-template-columns: 1fr auto;
    gap: 12px;
  }
  .grantline label {
    grid-column: 1/-1;
  }
  .client {
    grid-template-columns: auto minmax(0, 1fr) auto;
    gap: 3px 9px;
  }
  .expiry {
    grid-area: 2/2;
  }
  .client > button,
  .client > .row {
    grid-area: 1/3/3/4;
  }
}
@container (max-width:455px) {
  .grantline {
    grid-template-columns: minmax(0, 1fr);
  }
  .durations {
    width: 100%;
  }
  .durations button {
    padding: 2px 4px;
  }
  .client > button,
  .client > .row {
    grid-area: 3/2/4/-1;
    justify-self: start;
    margin-top: 6px;
  }
  .panel:not(.clients) {
    padding: 14px;
  }
}
</style>
