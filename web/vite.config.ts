/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // Geliştirme: `docker run -p 5173:5173 --add-host=host.docker.internal:host-gateway ... npx vite --host`
  // (konteynerden ana makinedeki Caddy'ye host.docker.internal ile erişilir).
  server: {
    proxy: { "/api": "http://host.docker.internal" },
  },
  test: {
    environment: "jsdom",
    globals: true,
    css: { include: [/styles\/theme\.css/] }, // contrast.test.ts belirteçleri ham metin olarak okur
    setupFiles: ["./src/test/setup.ts"],
  },
});
