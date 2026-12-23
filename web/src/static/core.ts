// 靜態版的遊戲核心：在 Web Worker 執行的 Go 程式（cmd/wasm），以訊息溝通。
import { FatalError, type Socket, type SocketHandlers, type Transport } from "../transport.ts";

/** 與其他瀏覽器的連線事件，交給核心（internal/peer）處理。 */
export type ToPeer =
  | { type: "peer.open"; link: number }
  | { type: "peer.text"; link: number; text: string }
  | { type: "peer.closed"; link: number }
  | { type: "peer.failed"; message: string }
  | { type: "peer.resume"; code: string };

/** 核心要求頁面操作與其他瀏覽器的連線，意義見 internal/peer 的 Network。 */
export type FromPeer =
  | { type: "peer.host"; code: string }
  | { type: "peer.join"; code: string }
  | { type: "peer.joined" }
  | { type: "peer.leave" }
  | { type: "peer.send"; link: number; text: string }
  | { type: "peer.close"; link: number }
  | { type: "peer.remember"; code: string };

/** 與好友的連線事件，意義見 internal/peer 的 FriendNetwork。 */
export type ToFriends =
  | { type: "friend.open"; link: number; room: string }
  | { type: "friend.text"; link: number; text: string }
  | { type: "friend.closed"; link: number }
  | { type: "friend.relays"; online: boolean };

export type FromFriends =
  | { type: "friend.rooms"; rooms: string[] }
  | { type: "friend.send"; link: number; text: string }
  | { type: "friend.close"; link: number };

/** 頁面送給核心的訊息。 */
export type ToCore =
  | ToPeer
  | ToFriends
  | { type: "request"; id: number; method: string; path: string; body: string }
  | { type: "export"; id: number }
  | { type: "import"; id: number; save: string }
  | { type: "socket.open"; socket: number }
  | { type: "socket.send"; socket: number; text: string }
  | { type: "socket.close"; socket: number };

/** 核心送給頁面的訊息。 */
export type FromCore =
  | FromPeer
  | FromFriends
  | { type: "ready"; version: string }
  | { type: "failed"; message: string }
  | { type: "response"; id: number; status: number; body: string }
  | { type: "exported"; id: number; save: string }
  | { type: "imported"; id: number; error: string }
  | { type: "socket.open"; socket: number }
  | { type: "socket.message"; socket: number; text: string }
  | { type: "socket.close"; socket: number; code: number; reason: string };

/** 與核心收發訊息的管道；測試時以假的取代 Worker。 */
export interface Port {
  post(message: ToCore): void;
  listen(handler: (message: FromCore) => void): void;
}

const LOCK = "swordspire-save";
/** 重新整理時，等前一個頁面釋放存檔的時間（毫秒）。 */
const LOCK_WAIT_MS = 1500;

/** 取得存檔的使用權直到頁面關閉；已有其他分頁在使用時失敗。 */
async function lockSave(): Promise<void> {
  // 舊瀏覽器或非安全來源沒有鎖定功能，這時不阻擋遊玩。
  if (!navigator.locks) return;
  await new Promise<void>((resolve, reject) => {
    navigator.locks
      .request(LOCK, { signal: AbortSignal.timeout(LOCK_WAIT_MS) }, () => {
        resolve();
        return new Promise(() => {}); // 持有到頁面關閉
      })
      .catch(reject);
  });
}

/** 取得存檔後建立 Worker 並載入遊戲核心；在那之前的訊息由 Core 等待 ready 才送出。 */
export function startCore(): Port {
  let worker: Worker | null = null;
  return {
    post: (message) => worker?.postMessage(message),
    listen: (handler) => {
      lockSave().then(
        () => {
          worker = new Worker(new URL("./worker.ts", import.meta.url), { type: "module" });
          worker.addEventListener("message", (event: MessageEvent<FromCore>) => handler(event.data));
          // 剛好在發布新版時開啟網頁，舊頁面指向的檔案可能已經不存在。
          worker.addEventListener("error", () => handler({ type: "failed", message: "遊戲載入失敗，請重新整理網頁。" }));
          worker.postMessage(new URL(import.meta.env.BASE_URL, location.href).href);
        },
        () => handler({ type: "failed", message: "遊戲已在另一個分頁開啟，請關閉那個分頁後重新整理。" }),
      );
    },
  };
}

function isPeer(message: FromCore): message is FromPeer {
  return message.type.startsWith("peer.");
}

function isFriends(message: FromCore): message is FromFriends {
  return message.type.startsWith("friend.");
}

/** 以核心回應請求與即時連線。 */
export class Core implements Transport {
  /** 核心可以使用時完成，回傳遊戲版本；無法啟動時以 FatalError 失敗。 */
  readonly ready: Promise<string>;
  /** 處理核心對其他瀏覽器的連線要求。 */
  onpeer: ((message: FromPeer) => void) | null = null;
  /** 處理核心對好友連線的要求。 */
  onfriends: ((message: FromFriends) => void) | null = null;
  readonly #port: Port;
  readonly #requests = new Map<number, (response: Response) => void>();
  readonly #saves = new Map<number, (result: string) => void>();
  readonly #sockets = new Map<number, { handlers: SocketHandlers; open: boolean }>();
  #last = 0;

  constructor(port: Port) {
    this.#port = port;
    this.ready = new Promise((resolve, reject) => {
      port.listen((message) => {
        if (message.type === "ready") resolve(message.version);
        else if (message.type === "failed") reject(new FatalError(message.message));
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

  /** 把連線事件交給核心。 */
  peer(message: ToPeer | ToFriends): void {
    this.#port.post(message);
  }

  /** 匯出整份存檔。 */
  async exportSave(): Promise<string> {
    await this.ready;
    const id = ++this.#last;
    return new Promise((resolve) => {
      this.#saves.set(id, resolve);
      this.#port.post({ type: "export", id });
    });
  }

  /** 以 save 取代存檔；回傳錯誤訊息，成功時是空字串，之後需重新載入頁面。 */
  async importSave(save: string): Promise<string> {
    await this.ready;
    const id = ++this.#last;
    return new Promise((resolve) => {
      this.#saves.set(id, resolve);
      this.#port.post({ type: "import", id, save });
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
    if (isPeer(message)) {
      this.onpeer?.(message);
      return;
    }
    if (isFriends(message)) {
      this.onfriends?.(message);
      return;
    }
    if (message.type === "exported" || message.type === "imported") {
      const resolve = this.#saves.get(message.id);
      this.#saves.delete(message.id);
      resolve?.(message.type === "exported" ? message.save : message.error);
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
