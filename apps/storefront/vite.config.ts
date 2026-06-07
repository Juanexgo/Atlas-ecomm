import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

export default defineConfig({
  plugins: [react()],
  // Load env (VITE_*) from the monorepo root .env, not just this app's folder.
  envDir: "../..",
  // host:true binds 0.0.0.0 (IPv4 + IPv6) so http://localhost AND 127.0.0.1 work in
  // the browser. Default Vite binds IPv6 ::1 only, which many browsers can't reach.
  server: { host: true, port: 5173 },
  build: {
    rollupOptions: {
      output: {
        manualChunks: {
          react: ["react", "react-dom"],
          router: ["@tanstack/react-router"],
          query: ["@tanstack/react-query"],
          motion: ["framer-motion"],
          supabase: ["@supabase/supabase-js"],
        },
      },
    },
  },
  test: { environment: "jsdom", globals: true },
});
