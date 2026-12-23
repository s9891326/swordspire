// 靜態版的 Web Worker：載入並執行 Go 編譯的遊戲核心。
// 核心啟動後自行設定 onmessage，之前收到的訊息先保留。

interface GoRuntime {
  importObject: WebAssembly.Imports;
  run(instance: WebAssembly.Instance): Promise<void>;
}

/** 只用到的 Worker 介面；專案的型別設定是 DOM，不含 DedicatedWorkerGlobalScope。 */
const scope = globalThis as unknown as {
  Go: new () => GoRuntime;
  onmessage: ((event: MessageEvent) => void) | null;
  postMessage(message: unknown): void;
};

const pending: MessageEvent[] = [];
const hold = (event: MessageEvent): void => void pending.push(event);

/** 公開檔案的檔名固定，網址帶版本才不會在更新後讀到快取的舊檔。 */
function asset(name: string, base: string): URL {
  const url = new URL(name, base);
  url.searchParams.set("v", import.meta.env.VITE_VERSION ?? "dev");
  return url;
}

async function start(base: string): Promise<void> {
  await import(/* @vite-ignore */ asset("wasm_exec.js", base).href);
  const response = await fetch(asset("game.bin", base));
  if (!response.ok || !response.body) throw new Error(`下載遊戲失敗（HTTP ${response.status}）`);
  const body = response.body.pipeThrough(new DecompressionStream("gzip"));
  const source = new Response(body, { headers: { "Content-Type": "application/wasm" } });
  const go = new scope.Go();
  const { instance } = await WebAssembly.instantiateStreaming(source, go.importObject);
  // run 在核心開始等待事件時返回控制權，這時 onmessage 已由核心接手。
  const finished = go.run(instance);
  for (const event of pending.splice(0)) scope.onmessage?.(event);
  await finished;
  throw new Error("遊戲核心意外結束");
}

// 第一則訊息是公開檔案所在的網址。
scope.onmessage = (event: MessageEvent<string>) => {
  scope.onmessage = hold;
  start(event.data).catch((error: unknown) => {
    scope.postMessage({ type: "failed", message: error instanceof Error ? error.message : String(error) });
  });
};
