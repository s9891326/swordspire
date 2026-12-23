// 替核心建立與管理瀏覽器之間的連線（WEB-06）。核心只知道連線編號，連線方式由這裡決定。
import type { FromPeer, ToPeer } from "./core.ts";
import type { Link, Rendezvous, RendezvousHandlers } from "./link.ts";

/** 找隊長的時限（毫秒）。 */
export const JOIN_TIMEOUT_MS = 30_000;
/** 離開後多久才真正中斷，讓最後的訊息送達。 */
export const LINGER_MS = 1000;

/** 需要瀏覽器的部分，測試時以假的取代。 */
export interface NetworkDeps {
  post(message: ToPeer): void;
  rendezvous(code: string, handlers: RendezvousHandlers): Rendezvous;
  /** 目前連得上的中繼站數量。 */
  openRelays(): number;
  /** 開始或結束尋找隊長，供畫面顯示。 */
  searching(active: boolean): void;
  /** 記住正在爬塔的隊伍，重新整理後接回；空字串代表不必再接回。 */
  remember(code: string): void;
}

/** 找不到隊長時的原因與可以嘗試的做法。 */
export function joinFailure(openRelays: number, blocked: boolean): string {
  if (blocked) return "找到隊長了，但兩邊的網路無法直接連線。請換個網路（例如手機熱點），或改由對方當隊長。";
  if (openRelays === 0) return "連不上配對用的中繼站。請檢查網路，或改用手動連線碼。";
  return "找不到隊長。請確認邀請碼，並請隊長保持網頁開啟；仍然不行時可改用手動連線碼。";
}

export class Network {
  readonly #deps: NetworkDeps;
  readonly #links = new Map<number, Link>();
  #last = 0;
  #room: Rendezvous | null = null;
  #timer: ReturnType<typeof setTimeout> | undefined;
  /** 每次進入或離開房間時更換，過期的非同步結果據此忽略。 */
  #session = {};
  /** 前一個房間完全關閉後才能再進入，否則相同邀請碼會拿到正在關閉的房間。 */
  #closing: Promise<void> = Promise.resolve();
  /** 已用手動連線碼連上的隊長，等核心要求加入時使用。 */
  #ready: { code: string; link: Link } | null = null;

  constructor(deps: NetworkDeps) {
    this.#deps = deps;
  }

  /** 執行核心的要求。 */
  handle(message: FromPeer): void {
    if (message.type === "peer.host") this.#enter(message.code, false);
    else if (message.type === "peer.join") {
      const ready = this.#ready;
      this.#ready = null;
      if (ready?.code === message.code) {
        this.#session = {};
        this.#add(ready.link);
      } else {
        ready?.link.close();
        this.#enter(message.code, true);
      }
    } else if (message.type === "peer.joined") this.#stopSearching();
    else if (message.type === "peer.leave") this.#leave();
    else if (message.type === "peer.remember") this.#deps.remember(message.code);
    else if (message.type === "peer.send") this.#links.get(message.link)?.send(message.text);
    else {
      const link = this.#links.get(message.link);
      this.#links.delete(message.link);
      if (link) setTimeout(() => link.close(), LINGER_MS);
    }
  }

  /** 隊長以手動連線碼連上一位隊員。 */
  accept(link: Link): void {
    this.#add(link);
  }

  /** 隊員以手動連線碼連上隊長；之後核心加入 code 時直接使用這條連線。 */
  prepare(code: string, link: Link): void {
    this.#ready?.link.close();
    this.#ready = { code, link };
  }

  #enter(code: string, joining: boolean): void {
    const session = (this.#session = {});
    let blocked = false;
    this.#stopSearching();
    if (joining) {
      this.#deps.searching(true);
      this.#timer = setTimeout(() => {
        this.#deps.post({ type: "peer.failed", message: joinFailure(this.#deps.openRelays(), blocked) });
      }, JOIN_TIMEOUT_MS);
    }
    void this.#closing.then(() => {
      if (this.#session !== session) return;
      this.#room = this.#deps.rendezvous(code, {
        link: (link) => {
          if (this.#session === session) this.#add(link);
        },
        failed: () => (blocked = true),
      });
    });
  }

  #add(link: Link): void {
    const id = ++this.#last;
    this.#links.set(id, link);
    // 設定 onmessage 時可能立刻交付保留的訊息，核心要先知道有這條連線。
    this.#deps.post({ type: "peer.open", link: id });
    link.onmessage = (text) => {
      if (this.#links.get(id) === link) this.#deps.post({ type: "peer.text", link: id, text });
    };
    link.onclose = () => {
      if (this.#links.delete(id)) this.#deps.post({ type: "peer.closed", link: id });
    };
  }

  #stopSearching(): void {
    clearTimeout(this.#timer);
    this.#deps.searching(false);
  }

  #leave(): void {
    this.#session = {};
    this.#stopSearching();
    const room = this.#room;
    const links = [...this.#links.values()];
    this.#room = null;
    this.#links.clear();
    if (!room && links.length === 0) return;
    this.#closing = this.#closing.then(async () => {
      await new Promise((resolve) => setTimeout(resolve, LINGER_MS));
      for (const link of links) link.close();
      await room?.leave();
    });
  }
}
