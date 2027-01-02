<script setup lang="ts">
import { ChevronRight } from "@lucide/vue";
defineProps<{ label: string; status?: string; active?: boolean }>();
</script>
<template>
  <details class="settings-panel">
    <summary>
      <slot name="icon" /><span>{{ label }}</span>
      <small v-if="status" :class="{ active }">{{ status }}</small>
      <ChevronRight class="arrow" />
    </summary>
    <div class="settings-body"><slot /></div>
  </details>
</template>
<style scoped>
.settings-panel {
  flex-shrink: 0;
  min-width: 0;
  border: 1px solid var(--line);
  border-radius: var(--radius, 9px);
  background: var(--surface, var(--bg));
  color: var(--fg);
  font-size: 13px;
}
.settings-panel summary {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 8px 12px;
  margin: 0;
  border-radius: inherit;
  font-weight: 500;
  color: var(--fg);
  list-style: none;
}
summary::-webkit-details-marker {
  display: none;
}
summary:hover {
  background: var(--surface-hover, var(--nav));
}
summary :deep(svg) {
  color: var(--blue);
  width: 16px;
  height: 16px;
}
summary .arrow {
  margin-left: auto;
  color: var(--muted);
  transition: transform 0.14s;
}
[open] > summary .arrow {
  transform: rotate(90deg);
}
summary small {
  font-size: 12px;
  font-weight: 400;
  color: var(--muted);
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
summary small.active {
  color: var(--blue);
}
.settings-body {
  padding: 10px 12px 12px;
  border-top: 1px solid var(--line);
  overflow-wrap: anywhere;
}
</style>
