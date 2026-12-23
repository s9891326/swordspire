// 替核心維持與好友的連線（WEB-08）：每位好友一個兩人專用的配對房間。
import type { FromFriends, ToFriends } from "./core.ts";
import type { Link, Rendezvous, RendezvousHandlers } from "./link.ts";

export interface FriendRoomsDeps {
  post(message: ToFriends): void;
  rendezvous(code: string, handlers: RendezvousHandlers): Rendezvous;
}

interface Room {
  /** 仍然要停留；為 false 時正在關閉。 */
  wanted: boolean;
  /** 進出房間的動作依序執行，否則很快移除又加回時會拿到正在關閉的房間。 */
  queue: Promise<void>;
  current: Rendezvous | null;
}

export class FriendRooms {
  readonly #deps: FriendRoomsDeps;
  readonly #rooms = new Map<string, Room>();
  readonly #links = new Map<number, Link>();
  #last = 0;
  #online: boolean | null = null;

  constructor(deps: FriendRoomsDeps) {
    this.#deps = deps;
  }

  /** 執行核心的要求。 */
  handle(message: FromFriends): void {
    if (message.type === "friend.rooms") this.#stay(new Set(message.rooms));
    else if (message.type === "friend.send") this.#links.get(message.link)?.send(message.text);
    else {
      this.#links.get(message.link)?.close();
      this.#links.delete(message.link);
    }
  }

  /** 回報目前連得上的中繼站數量；只有可用與否改變時才告訴核心。 */
  relays(open: number): void {
    const online = open > 0;
    if (online === this.#online) return;
    this.#online = online;
    this.#deps.post({ type: "friend.relays", online });
  }

  #stay(wanted: Set<string>): void {
    for (const [name, room] of this.#rooms) {
      if (room.wanted && !wanted.has(name)) this.#change(name, room, false);
    }
    for (const name of wanted) {
      const room = this.#rooms.get(name) ?? { wanted: false, queue: Promise.resolve(), current: null };
      this.#rooms.set(name, room);
      if (!room.wanted) this.#change(name, room, true);
    }
  }

  #change(name: string, room: Room, wanted: boolean): void {
    room.wanted = wanted;
    room.queue = room.queue.then(async () => {
      if (room.wanted === (room.current !== null)) return; // 排隊期間又改回來
      if (room.wanted) {
        room.current = this.#deps.rendezvous(name, { link: (link) => this.#add(name, room, link), failed: () => {} });
        return;
      }
      const closing = room.current;
      room.current = null;
      await closing?.leave().catch(() => {});
    });
  }

  #add(name: string, room: Room, link: Link): void {
    if (!room.wanted) {
      link.close();
      return;
    }
    const id = ++this.#last;
    this.#links.set(id, link);
    this.#deps.post({ type: "friend.open", link: id, room: name });
    link.onmessage = (text) => {
      if (this.#links.get(id) === link) this.#deps.post({ type: "friend.text", link: id, text });
    };
    link.onclose = () => {
      if (this.#links.delete(id)) this.#deps.post({ type: "friend.closed", link: id });
    };
  }
}
