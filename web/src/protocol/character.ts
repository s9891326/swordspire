// 角色、裝備與戰鬥紀錄。

import type { Option } from "./catalog.ts";

export type Slot = "main_hand" | "off_hand" | "body" | "accessory_1" | "accessory_2";

/** 角色持有的一件裝備。 */
export interface Equipment {
  id: number;
  item: Option;
  kind: "main_hand" | "off_hand" | "body" | "accessory";
  /** 空字串代表在背包。 */
  slot: Slot | "";
  attack: number;
  defense: number;
  strength: number;
  agility: number;
  /** 品質百分比，標準為 100；舊資料沒有這個欄位。 */
  quality?: number;
  enhance: number;
  /** 依序每一級選的強化方向 ID；舊資料沒有這個欄位。 */
  enhance_steps?: string[];
  /** 命名鑄劍的名字與各屬性百分比；其他裝備沒有這個欄位。 */
  forged?: { name: string; attack_pct: number; strength_pct: number; agility_pct: number };
  /** 製作者署名；不是製作出來的裝備沒有這個欄位。 */
  maker?: string;
  /** 商店收購價，0 代表不收購。 */
  sell_price: number;
  /** 已鎖定：不能賣出或分解。舊資料沒有這個欄位。 */
  locked?: boolean;
  /** 稀有度；舊資料沒有這個欄位時視為普通。 */
  rarity?: "common" | "fine" | "rare" | "epic" | "legendary";
  /** 飾品特效說明。 */
  effects?: string[];
  /** 分解可拆回的素材；依目前耐久折算，耐久低的武器可能是空的。 */
  salvage?: { item: Option; quantity: number }[];
  /** 可以分解；舊資料沒有這個欄位時以 salvage 是否為空判斷。 */
  can_salvage?: boolean;
  /** 主手武器的耐久；其他裝備沒有。 */
  durability?: Durability;
}

/** 武器的耐久；low 表示低於警告門檻。 */
export interface Durability {
  current: number;
  max: number;
  low: boolean;
}

/** /api/character 的回應，欄位定義以 internal/account/character_http.go 為準。 */
export interface Character {
  name: string;
  /** 掛上的稱號，空字串代表沒有。 */
  title: string;
  weapon: Option;
  level: number;
  exp: number;
  /** 0 代表已滿級。 */
  exp_next: number;
  unspent_points: number;
  vitality: number;
  spirit: number;
  luck: number;
  hp: number;
  sp: number;
  attack: number;
  defense: number;
  strength: number;
  agility: number;
  coins: number;
  items: (Option & { kind: "material" | "consumable"; description?: string; quantity: number; sell_price: number; locked?: boolean; stats?: string[] })[];
  equipment: Equipment[];
  proficiency: number;
  /** 主手空著（武器碎裂後）：以拳頭出戰，沒有劍技。 */
  unarmed?: boolean;
  /** 鍛造熟練度；舊資料沒有這個欄位。 */
  forging?: number;
  /** equipped 是已放進劍技欄。 */
  skills: (Option & { unlock_at: number; unlocked: boolean; equipped: boolean; info: MoveInfo })[];
  /** 目前武器普通攻擊的說明。 */
  basic_attack: MoveInfo;
  /** 劍技欄位數。 */
  skill_slots: number;
  /** 各能力值的效果說明，由伺服器依遊戲數值產生。 */
  attribute_help: Record<"strength" | "agility" | "vitality" | "spirit" | "luck", string>;
  /** 由能力值與武器換算出的暴擊率、功速、招架與閃避等數值，由伺服器計算。 */
  /** 可選的起始關（全塔序號，遞增），第 1 關一定有。 */
  start_floors?: number[];
  derived?: { name: string; value: string; cap: string; note: string }[];
  /** 各武器的熟練度，包含沒有練過的武器。 */
  proficiencies: { weapon: Option; points: number }[];
  record: CharacterRecord;
  /** 剛開放、還沒通過任何一關的新層第 1 關（全塔序號）；0 代表沒有。 */
  new_layer_stage: number;
}

/** 一個招式的說明卡；文字與數值都由伺服器產生。 */
export interface MoveInfo {
  id: string;
  name: string;
  description: string;
  lines: string[];
}

/** 角色累積的戰鬥紀錄。 */
export interface CharacterRecord {
  clears: number;
  wipes: number;
  /** 通過的最高關（全塔序號）；0 代表還沒通過任何一關。 */
  highest_floor: number;
  damage: number;
  taken: number;
  parries: number;
  switches: number;
}

/** 一位角色整趟的戰後統計。 */
export interface Stat {
  id: string;
  name: string;
  damage: number;
  parries: number;
  taken: number;
  switches: number;
}
