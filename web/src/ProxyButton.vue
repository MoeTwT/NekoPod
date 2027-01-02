<script setup lang="ts">
import { ref } from "vue";
import { Cable, X } from "@lucide/vue";
import Proxies from "./Proxies.vue";
const { label = "镜像拉取代理设置" } = defineProps<{ label?: string }>();
const emit = defineEmits<{ visible: [boolean] }>();
const dialog = ref<HTMLDialogElement>();
const active = ref(false),
  editing = ref(false);
function open() {
  active.value = true;
  emit("visible", true);
  dialog.value?.showModal();
}
function close() {
  if (editing.value) return;
  dialog.value?.close();
  active.value = false;
  emit("visible", false);
}
</script>
<template>
  <button
    class="proxy-button"
    type="button"
    :title="label"
    :aria-label="label"
    @click="open"
  >
    <Cable />
  </button>
  <Teleport to="#dialogs">
    <dialog
      ref="dialog"
      :aria-label="label"
      @cancel.prevent="close"
      @keydown.esc.stop.prevent="close"
    >
      <Proxies v-if="active" @editing="editing = $event">
        <button
          type="button"
          title="关闭代理设置"
          :disabled="editing"
          @click="close"
        >
          <X />
        </button>
      </Proxies>
    </dialog>
  </Teleport>
</template>
<style scoped>
.proxy-button {
  min-height: 34px;
  min-width: 34px;
  padding: 7px;
  color: var(--muted);
  background: var(--surface, var(--bg));
}
.proxy-button:hover {
  color: var(--blue);
  background: var(--tint);
}

dialog {
  width: min(680px, 94vw);
  max-height: 90vh;
  background: var(--surface, var(--bg));
  color: var(--fg);
  border: 1px solid var(--line);
  padding: 18px 22px;
  border-radius: 12px;
  box-shadow: var(--shadow, 0 18px 70px #09193140);
}
dialog::backdrop {
  background: #08152d70;
}
dialog :deep(.tools) {
  margin-top: 0;
}
</style>
