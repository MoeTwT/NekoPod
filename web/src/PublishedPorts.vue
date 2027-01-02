<script setup lang="ts">
import { ExternalLink } from "@lucide/vue";
import type { Row } from "./store";

defineProps<{ row: Row; detail?: boolean }>();
type Port = NonNullable<Row["Ports"]>[number];

// The CGI only accepts a private IP literal for a direct LAN session.
// Never use a domain / reverse proxy as a proxy for the NAS address.
const host = window.location.hostname;
const directIPv4 =
  /^(?:10\.\d+|172\.(?:1[6-9]|2\d|3[01])|192\.168)\.\d+\.\d+$/.test(host);
function local(ip: string) {
  return ip.startsWith("127.") || ip === "::1" || ip === "[::1]";
}
function canOpen(p: Port) {
  return (
    directIPv4 &&
    (!p.host_ip || p.host_ip === "0.0.0.0" || p.host_ip === host) &&
    (p.protocol || "tcp").toLowerCase() === "tcp" &&
    Number.isInteger(p.host_port) &&
    p.host_port > 0 &&
    p.host_port <= 65535
  );
}
</script>
<template>
  <div
    v-for="p in row.Ports"
    :key="p.host_ip + '/' + p.host_port + '/' + p.protocol"
    class="published"
  >
    <span
      >{{ p.host_ip || "0.0.0.0" }}:{{ p.host_port }} →
      {{ p.container_port }}/{{ p.protocol || "tcp" }}</span
    >
    <span v-if="local(p.host_ip || '')" class="limited"
      >仅 NAS 本机{{ detail ? "，电脑无法直连" : "" }}</span
    >
    <a
      v-else-if="row.State === 'running' && canOpen(p)"
      :href="'http://' + host + ':' + p.host_port + '/'"
      target="_blank"
      rel="noopener noreferrer"
      :title="'仅在信任容器时访问 http://' + host + ':' + p.host_port + '/'"
    >
      测试 HTTP<ExternalLink />
    </a>
    <span v-else-if="detail && (!p.host_ip || p.host_ip === '0.0.0.0')"
      >监听所有 IPv4 地址</span
    >
  </div>
  <span v-if="detail && !row.Ports?.length">未发布端口</span>
</template>
<style scoped>
.published {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 2px 8px;
  margin-top: 3px;
  font-size: 12px;
  color: var(--muted);
  white-space: normal;
  overflow-wrap: anywhere;
}
.published span:first-child {
  font-family: ui-monospace, monospace;
  user-select: text;
}
.limited {
  color: var(--warn);
}
a {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  color: var(--blue);
  text-decoration: none;
  white-space: nowrap;
}
a:hover,
a:focus-visible {
  text-decoration: underline;
}
svg {
  width: 12px;
  height: 12px;
}
</style>
