import { defineConfig } from "vite";

const server = "127.0.0.1:8080";

export default defineConfig({
  server: {
    proxy: {
      // changeOrigin 必須是 false：伺服器只接受 Origin 與 Host 相同的 WebSocket 連線。
      "/api": { target: `http://${server}`, changeOrigin: false },
      "/ws": { target: `ws://${server}`, ws: true, changeOrigin: false },
    },
  },
});
