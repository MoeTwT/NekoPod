<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref } from "vue";
import { EditorView, basicSetup } from "codemirror";
import { yaml } from "@codemirror/lang-yaml";
import { oneDark } from "@codemirror/theme-one-dark";
import { unifiedMergeView } from "@codemirror/merge";
import { completeFromList } from "@codemirror/autocomplete";
const props = defineProps<{ value: string; env: boolean; original?: string }>();
const emit = defineEmits<{ change: [text: string] }>();
const host = ref<HTMLDivElement>();
let view: EditorView;
onMounted(() => {
  const language = yaml();
  const keys =
    "services image x-nekopod-proxy container_name user volumes ports command environment entrypoint depends_on restart read_only cpuset cpus pids_limit mem_limit cpu_shares".split(
      " ",
    );
  const dark = getComputedStyle(host.value!).colorScheme === "dark";
  view = new EditorView({
    parent: host.value,
    doc: props.value,
    extensions: [
      basicSetup,
      EditorView.lineWrapping,
      ...(dark ? [oneDark] : []),
      ...(props.env
        ? []
        : [
            language,
            language.language.data.of({
              autocomplete: completeFromList(
                keys.map((k) => ({
                  label: k,
                  apply: k + ": ",
                  type: "property",
                })),
              ),
            }),
          ]),
      ...(props.original === undefined
        ? []
        : [
            unifiedMergeView({
              original: props.original,
              mergeControls: false,
            }),
          ]),
      EditorView.contentAttributes.of({
        "aria-label": "项目文件内容",
        autocapitalize: "off",
        spellcheck: "false",
      }),
      EditorView.updateListener.of((u) => {
        if (u.docChanged) emit("change", u.state.doc.toString());
      }),
    ],
  });
});
onBeforeUnmount(() => view?.destroy());
</script>
<template><div ref="host" class="editor" /></template>
<style scoped>
.editor {
  flex: 1;
  min-height: 166px;
  overflow: hidden;
  border: 1px solid var(--line);
  border-radius: 9px;
}
.editor:focus-within {
  border-color: var(--blue);
}
.editor :deep(.cm-editor.cm-focused) {
  outline: none;
}
.editor :deep(.cm-editor) {
  height: 100%;
  font:
    13px/1.65 ui-monospace,
    "SFMono-Regular",
    Consolas,
    monospace;
}
.editor :deep(.cm-scroller) {
  overflow: auto;
}
.editor :deep(.cm-content) {
  padding: 12px 4px;
}
</style>
