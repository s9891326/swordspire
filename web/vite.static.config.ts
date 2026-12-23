import { defineConfig } from "vite";

// 靜態網頁版（docs/requirements/08-static-web.md）：不需要伺服器，資源用相對路徑。
export default defineConfig({
  mode: "static",
  base: "./",
  publicDir: "static",
  worker: { format: "es" },
  build: { outDir: "dist-static", rolldownOptions: { input: ["index.html", "probe.html"] } },
});
