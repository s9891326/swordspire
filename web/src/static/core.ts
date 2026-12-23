// 啟動靜態版的遊戲核心（Web Worker）。

/** 建立 Worker 並開始載入遊戲核心；訊息由呼叫端監聽。 */
export function startCore(): Worker {
  const worker = new Worker(new URL("./worker.ts", import.meta.url), { type: "module" });
  worker.postMessage(new URL(import.meta.env.BASE_URL, location.href).href);
  return worker;
}
