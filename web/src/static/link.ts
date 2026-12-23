// 兩個瀏覽器之間的直接連線（WebRTC），以邀請碼配對（WEB-06）。
// 配對資訊經公共中繼站交換並以邀請碼加密，連上之後的資料不經過中繼站。
import { defaultRelayUrls, getRelaySockets, joinRoom } from "trystero";
import { numbered, ordered } from "./ordered.ts";

const APP_ID = "swordspire";

/** 與一位對方的連線。訊息依序、可靠送達。 */
export interface Link {
  send(text: string): void;
  close(): void;
  onmessage: ((text: string) => void) | null;
  onclose: (() => void) | null;
}

export interface Rendezvous {
  leave(): Promise<void>;
}

export interface RendezvousHandlers {
  link(link: Link): void;
  /** 找到對方但無法直連。 */
  failed(): void;
}

/** 以 code 進入配對，每連上一位對方就呼叫一次 link。 */
export function rendezvous(code: string, handlers: RendezvousHandlers): Rendezvous {
  const room = joinRoom({ appId: APP_ID, password: code, relayConfig: { warnOnRelayFailure: false } }, code);
  const data = room.makeAction<string>("data");
  const links = new Map<string, Link>();
  const inboxes = new Map<string, (message: string) => void>();
  const drop = (id: string): void => {
    const link = links.get(id);
    if (!link) return;
    links.delete(id);
    inboxes.delete(id);
    link.onclose?.();
  };
  room.onPeerJoin(({ peerId }) => {
    const number = numbered();
    const link: Link = {
      send: (text) => {
        if (links.get(peerId) === link) void data.send(number(text), { target: peerId }).catch(() => drop(peerId));
      },
      close: () => {
        links.delete(peerId);
        inboxes.delete(peerId);
      },
      onmessage: null,
      onclose: null,
    };
    links.set(peerId, link);
    inboxes.set(peerId, ordered((text) => link.onmessage?.(text)));
    handlers.link(link);
  });
  data.onMessage((text, { peerId }) => inboxes.get(peerId)?.(text));
  room.onPeerLeave(({ peerId }) => drop(peerId));
  room.onError((error) => {
    if (error.code === "peer-connect-failed") handlers.failed();
  });
  return {
    leave: async () => {
      for (const id of [...links.keys()]) drop(id);
      await room.leave();
    },
  };
}

/** 目前連得上的中繼站數量與總數。 */
export function relays(): { open: number; total: number } {
  const sockets = Object.values(getRelaySockets());
  return {
    open: sockets.filter((s) => s.readyState === WebSocket.OPEN).length,
    total: sockets.length || defaultRelayUrls.length,
  };
}
