<script setup lang="ts">
import { computed, ref, watch } from "vue";
import { call } from "./store";

const props = defineProps<{ image: string }>();
const hostPort = defineModel<number | "">("hostPort", { required: true });
const port = defineModel<number | "">("port", { required: true });
const ports = ref<number[]>([]);
watch(
  () => props.image,
  async (id, _, onCleanup) => {
    ports.value = [];
    if (!/^[0-9a-f]{64}$/.test(id)) return;
    const controller = new AbortController();
    onCleanup(() => controller.abort());
    try {
      const exposed: string[] = await call(
        { Action: "image-ports", Target: id },
        controller.signal,
      );
      if (controller.signal.aborted || !Array.isArray(exposed)) return;
      // The standalone create form only publishes one TCP port.
      ports.value = [
        ...new Set(
          exposed
            .filter((s) => /^[1-9]\d{0,4}\/tcp$/.test(s))
            .map((s) => Number(s.split("/")[0]))
            .filter((p) => p <= 65535),
        ),
      ];
    } catch {
      // Image metadata is optional. Manual port entry remains available.
    }
  },
  { immediate: true },
);
const choices = computed(() =>
  ports.value.filter((p) => !port.value || p === port.value),
);
function suggestedHost(p: number) {
  // Unprivileged NAS ports start at 1024, e.g. 80/tcp suggests 8080.
  return hostPort.value || (p < 1024 ? p + 8000 : p);
}
function choose(p: number) {
  if (!hostPort.value) hostPort.value = suggestedHost(p);
  if (!port.value) port.value = p;
}
</script>
<template>
  <div class="port-options" v-if="choices.length && (!hostPort || !port)">
    <span>镜像端口</span>
    <button
      type="button"
      v-for="p of choices"
      :key="p"
      :title="'填入 NAS 端口 ' + suggestedHost(p) + ' 和容器端口 ' + p"
      @click="choose(p)"
    >
      {{ suggestedHost(p) }} → {{ p }}/tcp
    </button>
  </div>
</template>
<style scoped>
.port-options {
  display: flex;
  gap: 6px;
  align-items: center;
  flex-wrap: wrap;
  margin-bottom: 10px;
  max-height: 100px;
  overflow: auto;
  font-size: 12px;
  color: var(--muted);
}
button {
  font-size: 12px;
  color: var(--blue);
  padding: 4px 8px;
  background: var(--tint);
  border-color: transparent;
}
button:hover {
  border-color: var(--blue);
}
</style>
