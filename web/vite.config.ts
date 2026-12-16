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
  build: {
    rollupOptions: {
      output: {
        // Sağlayıcı kodu uygulama kodundan ayrılır: dağıtımlar arasında tarayıcı önbelleğinde kalır.
        // @tanstack/react-table ve react-virtual yalnız tembel sayfalarda kullanıldığından ayrı bırakılır.
        manualChunks(id) {
          if (!id.includes("node_modules")) return undefined;
          if (/node_modules\/(react|react-dom|scheduler)\//.test(id)) return "vendor-react";
          if (/node_modules\/@tanstack\/(react-query|query-core)\//.test(id)) return "vendor-query";
          if (/node_modules\/@radix-ui\//.test(id)) return "vendor-radix";
          return undefined;
        },
      },
    },
  },
  test: {
    environment: "jsdom",
    globals: true,
    css: { include: [/styles\/theme\.css/] }, // contrast.test.ts belirteçleri ham metin olarak okur
    setupFiles: ["./src/test/setup.ts"],
  },
});
