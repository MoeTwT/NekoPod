import { defineConfig } from "vite";
import vue from "@vitejs/plugin-vue";
export default defineConfig({
  base: "./",
  plugins: [vue()],
  build: {
    assetsInlineLimit: 0,
    target: "es2022",
    rollupOptions: {
      output: {
        // Keep the SVG renderer alongside the lazy-loaded statistics view.
        manualChunks(id) {
          if (id.includes("/node_modules/zrender/")) return "chart-renderer";
        },
      },
    },
  },
});
