import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    host: "0.0.0.0",
    allowedHosts: true,
    proxy: {
      "/api": {
        target: "http://127.0.0.1:8080",
        changeOrigin: true,
      },
    },
  },
  build: {
    chunkSizeWarningLimit: 4000,
    rollupOptions: {
      output: {
        // 单包构建:此前 vendor 分包/默认分包都曾在生产环境出现「React 已挂载但
        // 渲染为空」的循环初始化问题,单包(inlineDynamicImports)最稳妥。
        inlineDynamicImports: true,
      },
    },
  },
  preview: {
    port: 4177,
    host: "127.0.0.1",
    proxy: {
      "/api": { target: "http://127.0.0.1:18080", changeOrigin: true },
    },
  },
});


