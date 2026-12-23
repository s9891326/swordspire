// 手動連線碼（WEB-06）：公共中繼站不能用時，由兩人自行傳遞連線資訊。
// 隊長產生連線碼，隊員貼上後得到回覆碼，隊長再貼上回覆碼就能連線。
import type { Link } from "./link.ts";

const ICE: RTCConfiguration = { iceServers: [{ urls: "stun:stun.cloudflare.com:3478" }] };
/** 等待收集連線路徑的時限；逾時就用已經找到的。 */
const GATHER_MS = 5000;
/** 單則訊息最多幾個字；更長的分段傳送，避免超過瀏覽器的上限。 */
const CHUNK = 16_000;
const PREFIX = "SS1.";

export class ManualError extends Error {}

export interface Signal {
  /** 隊伍的邀請碼。 */
  code: string;
  kind: "offer" | "answer";
  sdp: string;
}

async function pump(data: Uint8Array<ArrayBuffer>, transform: GenericTransformStream): Promise<Uint8Array> {
  const stream = new Blob([data]).stream().pipeThrough(transform as TransformStream<Uint8Array, Uint8Array>);
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

/** 把連線資訊壓縮成可以貼在聊天軟體的一行文字。 */
export async function encodeSignal(signal: Signal): Promise<string> {
  const bytes = await pump(new TextEncoder().encode(JSON.stringify(signal)), new CompressionStream("deflate-raw"));
  const text = btoa(String.fromCharCode(...bytes));
  return PREFIX + text.replaceAll("+", "-").replaceAll("/", "_").replaceAll("=", "");
}

export async function decodeSignal(text: string, kind: Signal["kind"]): Promise<Signal> {
  // 聊天軟體可能會換行。
  const compact = text.replace(/\s+/g, "");
  let signal: Partial<Signal> | null = null;
  try {
    if (!compact.startsWith(PREFIX)) throw new Error("沒有開頭");
    const raw = atob(compact.slice(PREFIX.length).replaceAll("-", "+").replaceAll("_", "/"));
    const bytes = await pump(Uint8Array.from(raw, (c) => c.charCodeAt(0)), new DecompressionStream("deflate-raw"));
    signal = JSON.parse(new TextDecoder().decode(bytes)) as Partial<Signal> | null;
  } catch {
    throw new ManualError("連線碼不完整，請重新複製整段文字。");
  }
  if (typeof signal?.code !== "string" || typeof signal.sdp !== "string") throw new ManualError("連線碼不正確。");
  if (signal.kind !== kind) {
    throw new ManualError(kind === "offer" ? "這是回覆碼，請貼上隊長產生的連線碼。" : "這是連線碼，請貼上隊員傳回的回覆碼。");
  }
  return { code: signal.code, kind, sdp: signal.sdp };
}

/** 把一則訊息切成數段，最後一段以「.」開頭，其餘以「+」開頭。 */
export function split(text: string): string[] {
  const parts: string[] = [];
  let at = 0;
  for (; text.length - at > CHUNK; at += CHUNK) parts.push(`+${text.slice(at, at + CHUNK)}`);
  parts.push(`.${text.slice(at)}`);
  return parts;
}

/** 把 split 切開的訊息接回來；還沒收完時回傳 null。 */
export function joiner(): (part: string) => string | null {
  let buffer = "";
  return (part) => {
    buffer += part.slice(1);
    if (part.startsWith("+")) return null;
    const text = buffer;
    buffer = "";
    return text;
  };
}

/** 開始接收前收到的訊息先保留；連上的時間由對方決定，第一則訊息可能早於自己準備好。 */
export function inbox(): { put(text: string): void; receiver: ((text: string) => void) | null } {
  const held: string[] = [];
  let receiver: ((text: string) => void) | null = null;
  return {
    put: (text) => (receiver ? receiver(text) : void held.push(text)),
    get receiver() {
      return receiver;
    },
    set receiver(next) {
      receiver = next;
      while (receiver && held.length > 0) receiver(held.shift()!);
    },
  };
}

function wrap(peer: RTCPeerConnection, channel: RTCDataChannel): Link {
  const join = joiner();
  const received = inbox();
  let closed = false;
  const link: Link = {
    send: (text) => {
      if (channel.readyState === "open") for (const part of split(text)) channel.send(part);
    },
    close: () => {
      closed = true;
      peer.close();
    },
    get onmessage() {
      return received.receiver;
    },
    set onmessage(next) {
      received.receiver = next;
    },
    onclose: null,
  };
  const lost = (): void => {
    if (closed) return;
    link.close();
    link.onclose?.();
  };
  channel.addEventListener("message", (event: MessageEvent<string>) => {
    const text = join(event.data);
    if (text !== null) received.put(text);
  });
  channel.addEventListener("close", lost);
  peer.addEventListener("connectionstatechange", () => {
    if (peer.connectionState === "failed") lost();
  });
  return link;
}

async function gathered(peer: RTCPeerConnection): Promise<string> {
  if (peer.iceGatheringState !== "complete") {
    await new Promise<void>((resolve) => {
      setTimeout(resolve, GATHER_MS);
      peer.addEventListener("icegatheringstatechange", () => {
        if (peer.iceGatheringState === "complete") resolve();
      });
    });
  }
  return peer.localDescription?.sdp ?? "";
}

/** 等待連線成功；兩邊的網路無法直連時失敗。 */
function opened(peer: RTCPeerConnection, channel: RTCDataChannel): Promise<Link> {
  return new Promise((resolve, reject) => {
    channel.addEventListener("open", () => resolve(wrap(peer, channel)));
    peer.addEventListener("connectionstatechange", () => {
      if (peer.connectionState === "failed") reject(new ManualError("兩邊的網路無法直接連線，請換個網路再試。"));
    });
  });
}

export interface Offer {
  text: string;
  /** 貼上隊員的回覆碼，連上後回傳連線。 */
  accept(answer: string): Promise<Link>;
  cancel(): void;
}

/** 隊長產生給一位隊員使用的連線碼。 */
export async function createOffer(code: string): Promise<Offer> {
  const peer = new RTCPeerConnection(ICE);
  const channel = peer.createDataChannel("swordspire");
  const link = opened(peer, channel);
  link.catch(() => {}); // 由 accept 的呼叫端處理
  await peer.setLocalDescription(await peer.createOffer());
  const text = await encodeSignal({ code, kind: "offer", sdp: await gathered(peer) });
  return {
    text,
    accept: async (answer) => {
      const signal = await decodeSignal(answer, "answer");
      if (signal.code !== code) throw new ManualError("這是別支隊伍的回覆碼。");
      if (peer.signalingState !== "have-local-offer") throw new ManualError("這組連線碼已經用過，請重新產生。");
      await peer.setRemoteDescription({ type: "answer", sdp: signal.sdp });
      return link;
    },
    cancel: () => peer.close(),
  };
}

/** 隊員貼上連線碼，得到要傳給隊長的回覆碼；隊長貼上後 link 完成。 */
export async function answerOffer(offer: string): Promise<{ code: string; text: string; link: Promise<Link> }> {
  const signal = await decodeSignal(offer, "offer");
  const peer = new RTCPeerConnection(ICE);
  const link = new Promise<Link>((resolve, reject) => {
    peer.addEventListener("datachannel", (event) => opened(peer, event.channel).then(resolve, reject));
    peer.addEventListener("connectionstatechange", () => {
      if (peer.connectionState === "failed") reject(new ManualError("兩邊的網路無法直接連線，請換個網路再試。"));
    });
  });
  link.catch(() => {});
  try {
    await peer.setRemoteDescription({ type: "offer", sdp: signal.sdp });
  } catch {
    throw new ManualError("連線碼不正確。");
  }
  await peer.setLocalDescription(await peer.createAnswer());
  return { code: signal.code, text: await encodeSignal({ code: signal.code, kind: "answer", sdp: await gathered(peer) }), link };
}
