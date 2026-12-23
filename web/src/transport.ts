// 與遊戲核心的傳輸層：伺服器版走 HTTP 與 WebSocket，靜態版走瀏覽器內的核心（WEB-02）。
// 其他模組一律經由這裡送請求與開連線。

/** 一條即時連線。訊息是 JSON 文字。 */
export interface Socket {
  readonly open: boolean;
  send(text: string): void;
  close(): void;
}

export interface SocketHandlers {
  open(): void;
  message(text: string): void;
  /** 連線中斷；code 見 auth.ts 的關閉碼。 */
  close(code: number): void;
}

export interface Transport {
  request(path: string, init?: RequestInit): Promise<Response>;
  connect(handlers: SocketHandlers): Socket;
}

/** 傳輸方式無法使用，重試也不會成功；訊息可直接顯示給玩家。 */
export class FatalError extends Error {}

/** 伺服器版：與提供網頁的伺服器通訊。 */
const server: Transport = {
  request: (path, init) => fetch(path, init),
  connect(handlers) {
    const scheme = location.protocol === "https:" ? "wss:" : "ws:";
    const ws = new WebSocket(`${scheme}//${location.host}/ws`);
    ws.addEventListener("open", () => handlers.open());
    ws.addEventListener("message", (event) => handlers.message(String(event.data)));
    ws.addEventListener("close", (event) => handlers.close(event.code));
    return {
      get open() {
        return ws.readyState === WebSocket.OPEN;
      },
      send: (text) => ws.send(text),
      close: () => ws.close(),
    };
  },
};

let current: Transport = server;

/** 改用其他傳輸方式；需在送出第一個請求前呼叫。 */
export function useTransport(transport: Transport): void {
  current = transport;
}

export function request(path: string, init?: RequestInit): Promise<Response> {
  return current.request(path, init);
}

export function connectSocket(handlers: SocketHandlers): Socket {
  return current.connect(handlers);
}
