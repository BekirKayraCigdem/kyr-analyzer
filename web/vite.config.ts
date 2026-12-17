/// <reference types="vitest/config" />
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [react(), tailwindcss()],
  // Geliştirme: `npx vite --host`; /api istekleri aynı makinedeki kyr-api'ye (127.0.0.1:8080) gider.
  server: {
    proxy: { "/api": "http://127.0.0.1:8080" },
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
