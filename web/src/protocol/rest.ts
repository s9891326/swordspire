// 整備點：關卡間收穫、可換的裝備與事件。

import type { Settlement, WeaponView } from "./battle.ts";
import type { StagePreview } from "./catalog.ts";

/** run.intermission：進入整備點時的收穫，欄位定義以 internal/battle/message.go 為準。 */
export interface Intermission {
  /** 剛打完的關（全塔序號）。 */
  cleared: number;
  /** 繼續時的關。 */
  next: number; // 0 代表已到本層最後一關，只能回城
  /** 隊長可以按繼續的 tick，與 battle.events 的 tick 同一時鐘。 */
  continue_at: number;
  /** 這一關已入帳的經驗等；伺服器沒有保存時省略。 */
  gained?: Settlement;
  /** 本趟尚未帶回城鎮的收穫。 */
  haul: { coins: number; items: { name: string; quantity: number }[] };
  /** 進整備點前遇到的關卡間事件；沒有時省略。 */
  event?: StageEvent;
  /** 自己剩下的回復藥水。 */
  potions: number;
  /** 下一關的資訊；已到本層最後一關時省略。 */
  upcoming?: StagePreview;
  /** 剛開放的新層第 1 關。 */
  opened?: StagePreview;
  /** 停在這個整備點的連續推進彙總；此時 gained 是推進期間的合計。 */
  advance?: AdvanceSummary;
  /** 自己的主手、副手與背包裡可換的武器；沒有裝備資料時省略。 */
  gear?: GearView;
}

/** 整備點可換上的主手武器或副手。 */
export interface Spare {
  equipment_id: number;
  name: string;
  slot: "main_hand" | "off_hand";
  weapon: string;
  attack: number;
  defense: number;
  durability: number;
  max_durability: number;
}

export interface GearView {
  weapon: WeaponView;
  off_hand?: string;
  spares: Spare[];
}

export interface AdvanceSummary {
  stages: number;
  reason: "done" | "boss" | "top" | "low_hp" | "timeout" | "weapon" | "weapon_low" | "boss_next";
  /** 期間增加的本趟收穫。 */
  coins: number;
  items: { name: string; quantity: number }[];
}

/** 關卡間事件對自己的影響。 */
export interface StageEvent {
  name: string;
  kind: "chest" | "spring" | "trap";
  line: string;
  coins: number;
  items: { name: string; quantity: number }[];
  /** HP / SP 的實際變化，陷阱的 HP 是負值。 */
  hp: number;
  sp: number;
}
