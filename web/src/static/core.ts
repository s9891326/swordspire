// 靜態版的遊戲核心：在 Web Worker 執行的 Go 程式（cmd/wasm），以訊息溝通。
import type { Socket, SocketHandlers, Transport } from "../transport.ts";

/** 頁面送給核心的訊息。 */
export type ToCore =
  | { type: "request"; id: number; method: string; path: string; body: string }
  | { type: "socket.open"; socket: number }
  | { type: "socket.send"; socket: number; text: string }
  | { type: "socket.close"; socket: number };

/** 核心送給頁面的訊息。 */
export type FromCore =
  | { type: "ready"; version: string }
  | { type: "failed"; message: string }
  | { type: "response"; id: number; status: number; body: string }
  | { type: "socket.open"; socket: number }
  | { type: "socket.message"; socket: number; text: string }
  | { type: "socket.close"; socket: number; code: number; reason: string };

/** 與核心收發訊息的管道；測試時以假的取代 Worker。 */
export interface Port {
  post(message: ToCore): void;
  listen(handler: (message: FromCore) => void): void;
}

/** 建立 Worker 並開始載入遊戲核心。 */
export function startCore(): Port {
  const worker = new Worker(new URL("./worker.ts", import.meta.url), { type: "module" });
  worker.postMessage(new URL(import.meta.env.BASE_URL, location.href).href);
  return {
    post: (message) => worker.postMessage(message),
    listen: (handler) => worker.addEventListener("message", (event: MessageEvent<FromCore>) => handler(event.data)),
  };
}

/** 核心無法啟動，message 可直接顯示給玩家。 */
export class CoreError extends Error {}

/** 以核心回應請求與即時連線。 */
export class Core implements Transport {
  /** 核心可以使用時完成，回傳遊戲版本；無法啟動時以 CoreError 失敗。 */
  readonly ready: Promise<string>;
  readonly #port: Port;
  readonly #requests = new Map<number, (response: Response) => void>();
  readonly #sockets = new Map<number, { handlers: SocketHandlers; open: boolean }>();
  #last = 0;

  constructor(port: Port) {
    this.#port = port;
    this.ready = new Promise((resolve, reject) => {
      port.listen((message) => {
        if (message.type === "ready") resolve(message.version);
        else if (message.type === "failed") reject(new CoreError(message.message));
        else this.#receive(message);
      });
    });
    // 由使用者決定何時處理失敗，避免出現未處理的錯誤。
    this.ready.catch(() => {});
  }

  async request(path: string, init: RequestInit = {}): Promise<Response> {
    await this.ready;
    const id = ++this.#last;
    return new Promise((resolve) => {
      this.#requests.set(id, resolve);
      const body = typeof init.body === "string" ? init.body : "";
      this.#port.post({ type: "request", id, method: init.method ?? "GET", path, body });
    });
  }

  connect(handlers: SocketHandlers): Socket {
    const id = ++this.#last;
    const state = { handlers, open: false };
    this.#sockets.set(id, state);
    this.#port.post({ type: "socket.open", socket: id });
    return {
      get open() {
        return state.open;
      },
      send: (text) => this.#port.post({ type: "socket.send", socket: id, text }),
      close: () => {
        state.open = false;
        if (this.#sockets.delete(id)) this.#port.post({ type: "socket.close", socket: id });
      },
    };
  }

  #receive(message: Exclude<FromCore, { type: "ready" | "failed" }>): void {
    if (message.type === "response") {
      const resolve = this.#requests.get(message.id);
      this.#requests.delete(message.id);
      // 204 等狀態的回應不可帶內文。
      const init = { status: message.status, headers: { "Content-Type": "application/json" } };
      resolve?.(new Response(message.body === "" ? null : message.body, init));
      return;
    }
    const socket = this.#sockets.get(message.socket);
    if (!socket) return;
    if (message.type === "socket.open") {
      socket.open = true;
      socket.handlers.open();
    } else if (message.type === "socket.message") {
      socket.handlers.message(message.text);
    } else {
      socket.open = false;
      this.#sockets.delete(message.socket);
      socket.handlers.close(message.code);
    }
  }
}
