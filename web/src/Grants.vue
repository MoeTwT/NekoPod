<script setup lang="ts">
import { checkAccess } from "./store";
import { onMounted, onUnmounted, ref } from "vue";
import { KeyRound, Copy, ShieldCheck } from "@lucide/vue";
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
let timer: number;
function hide() {
  secret.value = "";
  copied.value = false;
  clearTimeout(timer);
}
async function request(body: object) {
  const res = await fetch("./api.cgi?view=grants", {
    method: "POST",
    cache: "no-store",
    headers: { "X-NekoPod": "1", "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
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
  document.addEventListener("visibilitychange", hide);
});
onUnmounted(() => {
  hide();
  document.removeEventListener("visibilitychange", hide);
});
</script>
<template>
  <section class="grants">
    <h2><ShieldCheck />只读 MCP 授权</h2>
    <p>
      客户端只能查看引擎版本、安全能力和资源数量。授权不包含容器名称、日志、环境变量或写入权限。
    </p>
    <p>
      在电脑上使用 nekopod-mcp，通过 stdio 接入 AI 客户端。DSM 地址为
      <code>{{ origin }}</code>。请使用与证书匹配的域名。
    </p>
    <div class="grantline">
      <label
        >客户端名称<input
          v-model.trim="name"
          placeholder="例如：工作电脑"
          maxlength="48"
      /></label>
      <label
        >有效期<select v-model.number="hours">
          <option value="1">1 小时</option>
          <option value="24">1 天</option>
          <option value="168">7 天</option>
          <option value="720">30 天</option>
        </select></label
      >
      <button
        class="primary"
        :disabled="pending || !name || !!secret"
        @click="change('issue')"
      >
        <KeyRound />新建授权
      </button>
    </div>
    <section v-if="secret" class="token">
      <p>密钥仅显示一次，90 秒后隐藏。请保存到本机私有密钥文件。</p>
      <code>{{ secret }}</code>
      <div class="ops">
        <button @click="copy">
          <Copy />{{ copied ? "已复制" : "复制密钥" }}</button
        ><button @click="hide">已保存，隐藏</button>
      </div>
    </section>
    <div v-if="problem" class="error">{{ problem }}</div>
    <div class="table">
      <table>
        <thead>
          <tr>
            <th>客户端</th>
            <th>到期时间</th>
            <th>操作</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="g in grants" :key="g.ID">
            <td :title="g.Name">{{ g.Name }}</td>
            <td>{{ new Date(g.Expires * 1000).toLocaleString() }}</td>
            <td>
              <div class="ops" v-if="ask === g.ID">
                <button @click="change('revoke', g.ID)" :disabled="pending">
                  确认撤销</button
                ><button @click="ask = ''">取消</button>
              </div>
              <button v-else @click="ask = g.ID" :disabled="pending">
                撤销
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!grants.length && !pending">暂无授权，MCP 访问已关闭。</p>
  </section>
</template>
<style scoped>
.grants {
  max-width: 850px;
  padding: 24px 0;
}
.grants h2 {
  display: flex;
  align-items: center;
  gap: 8px;
}
.grants p {
  margin: 12px 0;
  color: var(--muted);
}
.grantline {
  display: flex;
  gap: 12px;
  align-items: end;
  flex-wrap: wrap;
  margin: 24px 0;
}
.grantline label {
  display: grid;
  gap: 6px;
}
.token {
  background: var(--nav);
  padding: 8px 18px;
  margin: 10px 0 22px;
  border: 1px solid var(--line);
  border-radius: 8px;
}
.token code {
  overflow-wrap: anywhere;
}
.token .ops {
  margin-top: 10px;
}
</style>
