<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, useId, watch } from "vue";
import { Check, ChevronDown } from "@lucide/vue";

type Item = { value: string; label: string; hint?: string; disabled?: boolean };
const props = defineProps<{
  items: Item[];
  label: string;
  placeholder?: string;
  disabled?: boolean;
}>();
const model = defineModel<string>();
const emit = defineEmits<{ change: [value: string] }>();
const current = computed(() =>
  props.items.find((i) => i.value === model.value),
);
const id = useId();
const native = typeof HTMLElement.prototype.showPopover !== "function";
const trigger = ref<HTMLButtonElement | HTMLSelectElement>();
const menu = ref<HTMLDivElement>();
const expanded = ref(false);
defineExpose({ focus: () => trigger.value?.focus() });

function position() {
  const rect = trigger.value?.getBoundingClientRect(),
    box = menu.value;
  if (!rect || !box) return;
  const width = Math.min(innerWidth - 16, Math.max(rect.width, 220));
  const below = innerHeight - rect.bottom - 12,
    above = rect.top - 12;
  const flip = below < Math.min(box.scrollHeight, 280) && above > below;
  Object.assign(box.style, {
    width: width + "px",
    left: Math.max(8, Math.min(rect.left, innerWidth - width - 8)) + "px",
    maxHeight: Math.max(48, Math.min(280, flip ? above : below)) + "px",
    top: flip ? "auto" : rect.bottom + 4 + "px",
    bottom: flip ? innerHeight - rect.top + 4 + "px" : "auto",
  });
}
function navigate(key: string) {
  const options = Array.from(
    menu.value?.querySelectorAll<HTMLButtonElement>("button:enabled") ?? [],
  );
  if (!options.length) return;
  const focused = options.findIndex((el) => el === document.activeElement);
  const selected = options.findIndex(
    (el) => el.getAttribute("aria-selected") === "true",
  );
  const start =
    selected >= 0 ? selected : key === "ArrowUp" ? options.length - 1 : 0;
  const index =
    key === "Home"
      ? 0
      : key === "End"
        ? options.length - 1
        : focused < 0
          ? start
          : (focused + (key === "ArrowUp" ? -1 : 1) + options.length) %
            options.length;
  options[index].focus({ preventScroll: true });
  options[index].scrollIntoView({ block: "nearest" });
}
function cleanup() {
  expanded.value = false;
  window.removeEventListener("resize", position);
  window.removeEventListener("scroll", position, true);
}
function close() {
  if (menu.value?.matches(":popover-open")) menu.value.hidePopover();
  cleanup();
  trigger.value?.focus({ preventScroll: true });
}
async function open(key = "ArrowDown") {
  if (!menu.value || props.disabled) return;
  if (expanded.value) {
    close();
    return;
  }
  expanded.value = true;
  await nextTick();
  if (!menu.value || !expanded.value) return;
  menu.value.showPopover();
  position();
  window.addEventListener("resize", position);
  window.addEventListener("scroll", position, true);
  navigate(key);
}
function keydown(e: KeyboardEvent) {
  if (["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) {
    e.preventDefault();
    if (expanded.value) navigate(e.key);
    else open(e.key);
  } else if (expanded.value && (e.key === "Escape" || e.key === "Tab")) {
    if (e.key === "Escape") {
      e.stopPropagation();
      e.preventDefault();
    }
    close();
  }
}
function pick(item: Item) {
  if (item.disabled || props.disabled) return;
  model.value = item.value;
  emit("change", item.value);
  close();
}
watch(
  () => props.disabled,
  (disabled) => {
    if (disabled && expanded.value) close();
  },
);
onBeforeUnmount(cleanup);
</script>
<template>
  <div v-if="native" class="choice-menu">
    <select
      ref="trigger"
      :aria-label="label"
      :disabled="disabled"
      :value="model ?? ''"
      @change="
        (event) => {
          const item = items.find(
            (i) => i.value === (event.target as HTMLSelectElement).value,
          );
          if (item) pick(item);
        }
      "
    >
      <option v-if="!current" disabled value="">
        {{ placeholder || label }}
      </option>
      <option
        v-for="item in items"
        :key="item.value"
        :value="item.value"
        :disabled="item.disabled"
      >
        {{ item.label }}
      </option>
    </select>
  </div>
  <div v-else class="choice-menu" @keydown="keydown">
    <button
      ref="trigger"
      class="trigger"
      type="button"
      :aria-label="label"
      :aria-expanded="expanded"
      :aria-controls="id"
      aria-haspopup="listbox"
      :disabled="disabled"
      :title="current?.label || placeholder || label"
      @click="open()"
    >
      <span :class="{ muted: !current }">{{
        current?.label ?? placeholder ?? label
      }}</span><ChevronDown />
    </button>
    <div
      ref="menu"
      :id="id"
      role="listbox"
      :aria-label="label"
      class="choices"
      popover="auto"
      @toggle="!menu?.matches(':popover-open') && cleanup()"
    >
      <template v-if="expanded">
        <button
          v-for="item in items"
          type="button"
          :key="item.value"
          role="option"
          :aria-selected="model === item.value"
          :disabled="item.disabled"
          tabindex="-1"
          @click="pick(item)"
        >
          <span
            >{{ item.label
            }}<small v-if="item.hint">{{ item.hint }}</small></span
          >
          <Check v-if="model === item.value" />
        </button>
        <small v-if="!items.length">暂无可选项</small>
      </template>
    </div>
  </div>
</template>
<style scoped>
.choice-menu,
.choice-menu select {
  min-width: 0;
  width: 100%;
}
.trigger,
.choices button {
  width: 100%;
  justify-content: space-between;
  text-align: left;
  font-size: 13px;
  gap: 8px;
}
.trigger {
  padding: 6px 10px;
  min-height: 34px;
}
.trigger span {
  overflow: hidden;
  text-overflow: ellipsis;
}
.trigger svg {
  width: 15px;
  height: 15px;
  color: var(--muted);
  transition: transform 0.15s;
}
.trigger[aria-expanded="true"] {
  border-color: var(--blue);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--blue) 13%, transparent);
}
.trigger[aria-expanded="true"] svg {
  transform: rotate(180deg);
  color: var(--blue);
}
.choices {
  position: fixed;
  margin: 0;
  padding: 4px;
  inset: auto;
  background: var(--surface, var(--bg));
  color: var(--fg);
  border: 1px solid var(--line);
  border-radius: 10px;
  box-shadow:
    0 10px 30px #081a3430,
    0 2px 6px #081a3412;
  overflow-y: auto;
  overscroll-behavior: contain;
}
.choices button {
  white-space: normal;
  overflow-wrap: anywhere;
  border: 0;
  background: transparent;
  padding: 8px 10px;
  line-height: 1.4;
  min-height: 34px;
  font-weight: 400;
}
.choices button:hover:not(:disabled),
.choices button:focus-visible {
  background: var(--surface-hover, var(--nav));
  color: var(--fg);
}
.choices button:focus-visible {
  outline: 1px solid var(--blue);
  outline-offset: -1px;
}
.choices button[aria-selected="true"] {
  background: var(--tint);
  color: var(--blue);
  font-weight: 600;
}
.choices small,
.muted {
  color: var(--muted);
}
.choices small {
  display: block;
  font-size: 12px;
  font-weight: 400;
  margin-top: 2px;
}
.choices > small {
  padding: 9px;
}
</style>
