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
    chunkSizeWarningLimit: 1500,
    rollupOptions: {
      output: {
        // Route-level code splitting (pages are already React.lazy).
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

