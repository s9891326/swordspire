// 商店與任務。

import type { Option } from "./catalog.ts";
import type { Equipment } from "./character.ts";

/** /api/shop 的一項販售道具。 */
export interface ShopItem extends Option {
  kind: "material" | "consumable" | "equipment";
  /** 裝備的部位。 */
  slot?: Equipment["kind"];
  price: number;
  /** 屬性說明；素材沒有。 */
  stats?: string[];
}

/** /api/quests 的一個任務，欄位定義以 internal/account/quest_http.go 為準。 */
export interface Quest {
  id: string;
  name: string;
  category: "guide" | "hunt" | "gather" | "craft";
  description: string;
  state: "locked" | "active" | "ready" | "done";
  /** target 是顯示名稱，不限目標時為空字串。 */
  goal: { type: "kill" | "floor" | "allocate" | "craft" | "deliver"; target: string; count: number; progress: number };
  reward: { exp: number; coins: number; items: { item: Option; quantity: number }[] };
}

/** /api/achievements 的一項成就，欄位定義以 internal/account/achievement_http.go 為準。 */
export interface Achievement {
  id: string;
  name: string;
  description: string;
  /** 解鎖後可掛上的稱號。 */
  title: string;
  unlocked: boolean;
  progress: number;
  count: number;
}

export interface Achievements {
  achievements: Achievement[];
  /** 掛上稱號的成就 ID，空字串代表沒有。 */
  selected: string;
}
