import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  base: process.env.ATLAS_ADMIN_BASE ?? "/",
  envDir: "../..",
  // host:true binds 0.0.0.0 (IPv4 + IPv6) so the browser can reach it on localhost.
  server: { host: true, port: 5174 },
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          react: ["react", "react-dom"],
          router: ["@tanstack/react-router"],
          query: ["@tanstack/react-query"],
          motion: ["framer-motion"],
          charts: ["recharts"],
        },
      },
    },
  },
  test: { environment: "jsdom", globals: true },
});
