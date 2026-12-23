// 前端共用的狀態與通知；各畫面模組透過 app 讀寫，不各自保存一份。
import { byId } from "./dom.ts";
import { bindFriends } from "./friendView.ts";
import { bindLeaderboard } from "./leaderboardView.ts";
import { announcement, createNotifier } from "./notice.ts";
import type { Achievements, Catalog, Character, EnhanceRules, Party, Quest, Recipes, ShopItem } from "./protocol.ts";
import { RequestIds } from "./shop.ts";
import { bindSound } from "./soundView.ts";
import type { Anchor, Battle } from "./state.ts";
import type { Socket } from "./transport.ts";

export const storage = () => window.localStorage;
export const unreachable = "無法連到伺服器";

export const styleSelect = byId<HTMLSelectElement>("style");
export const weaponPick = byId<HTMLFieldSetElement>("weapon-pick");
export const weaponCards = byId("weapon-cards");
export const startButton = byId<HTMLButtonElement>("start");
export const eventButton = byId<HTMLButtonElement>("event-start");
export const refillSelects = [...document.querySelectorAll<HTMLSelectElement>("[data-refill]")];
export const retryButton = byId<HTMLButtonElement>("retry");
export const createButton = byId<HTMLButtonElement>("create");
export const attributeButtons = [...document.querySelectorAll<HTMLButtonElement>("[data-attribute]")];

interface AppState {
  catalog: Catalog | null;
  socket: Socket | null;
  battle: Battle | null;
  character: Character | null;
  /** 目前所在的隊伍；連線中斷就離開隊伍。 */
  party: Party | null;
  /** 建立角色、分配屬性點或買賣的請求尚未回應。 */
  saving: boolean;
  /** 商店販售的道具；第一次打開商店時才讀取。 */
  stock: ShopItem[];
  recipes: Recipes | null;
  enhanceRules: EnhanceRules | null;
  quests: Quest[];
  achievements: Achievements | null;
  /** 已送出 battle.start、還沒收到回應。 */
  starting: boolean;
  seq: number;
  anchor: Anchor;
}

export const app: AppState = {
  catalog: null,
  socket: null,
  battle: null,
  character: null,
  party: null,
  saving: false,
  stock: [],
  recipes: null,
  enhanceRules: null,
  quests: [],
  achievements: null,
  starting: false,
  seq: 0,
  anchor: { tick: 0, at: 0 },
};

export const requestIds = new RequestIds();
export const sound = bindSound(storage);

export function connected(): boolean {
  return app.socket?.open === true;
}

export function send(type: string, data: object): void {
  // 下一個操作開始時收掉前一則訊息。
  notify("");
  app.socket?.send(JSON.stringify({ type, seq: ++app.seq, data }));
}

export const notify = createNotifier((next) => {
  const { text, kind, canRetry } = next;
  const spoken = announcement(next);
  byId("announce-status").textContent = spoken.status;
  byId("announce-alert").textContent = spoken.alert;
  const panel = byId("notice");
  byId("notice-text").textContent = text;
  panel.dataset.kind = kind;
  panel.hidden = text === "";
  retryButton.hidden = !canRetry;
  // 需要重新連線時不能關掉，否則按鈕跟著消失。
  byId("notice-close").hidden = canRetry;
});

export const friends = bindFriends({ send, notify, party: () => app.party, connected });
export const ranks = bindLeaderboard(notify);
