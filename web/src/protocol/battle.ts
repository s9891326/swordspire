// 戰鬥畫面的狀態、事件與結算。

import type { Option } from "./catalog.ts";
import type { Stat } from "./character.ts";

export interface Act {
  skill_id?: string;
  name: string;
  telegraph?: string;
  /** 範圍攻擊沒有目標。 */
  target_id?: string;
  impact_tick: number;
}

/** 怪物最近一次有判定結果的攻擊。 */
export interface Strike {
  name: string;
  /** 打到多名目標時省略。 */
  target_id?: string;
  damage: number;
  /** 只要有一段命中就是 hit。 */
  outcome: "hit" | "parried" | "dodged";
}

export interface Fighter {
  id: string;
  name: string;
  team: string;
  hp: number;
  max_hp: number;
  sp: number;
  max_sp: number;
  phase: string;
  /** 破綻或暈眩結束的 tick；其他階段省略。 */
  phase_end?: number;
  mode?: string;
  /** 目前的狀態異常名稱；沒有時省略。 */
  statuses?: string[];
  action?: Act;
  /** 怪物可破壞的部位；沒有部位時省略。 */
  parts?: Part[];
  /** 怪物在這一關最近一次攻擊的結果；還沒出手時省略。 */
  strike?: Strike;
  /** 玩家角色的主手武器與耐久；沒有耐久資料時省略。 */
  weapon?: WeaponView;
  /** 玩家角色的等級；沒有資料時省略。 */
  level?: number;
}

/** 戰鬥中與整備點顯示的主手武器；broken 代表武器已碎裂，徒手戰鬥。 */
export interface WeaponView {
  name: string;
  /** 武器種類（例如細劍、雙手斧）；徒手時省略。 */
  kind?: string;
  durability: number;
  max_durability: number;
  low: boolean;
  broken?: boolean;
}

export interface Part {
  id: string;
  name: string;
  /** 破壞後為 0。 */
  hp: number;
  max_hp: number;
  broken: boolean;
}

export type Category = "ally" | "enemy" | "warning" | "system";

export type LineTag =
  | "telegraph"
  | "parry"
  | "dodge"
  | "interrupt"
  | "broken"
  | "switch"
  | "critical"
  | "defeated"
  | "revived"
  | "phase"
  | "enrage"
  | "weapon"
  | "clear"
  | "wipe"
  | "stage";

export interface Line {
  seq: number;
  tick: number;
  category: Category;
  text: string;
  /** 結構化標記；沒有時省略。 */
  tags?: LineTag[];
  /** 傷害數字在 text 中的起點與長度；沒有傷害時省略（起點為 0 時也省略起點）。 */
  damage_at?: number;
  damage_len?: number;
  /** 這行提到的招式，以及招式名稱各次出現的起點與長度；沒有提到時省略。 */
  move_id?: string;
  move_at?: number[];
  move_len?: number;
  /** 這行在參戰者卡片上浮出的效果；沒有時省略。 */
  effect?: Effect;
}

export type EffectKind = "damage" | "critical" | "blocked" | "heal" | "parry" | "dodge";

/** 卡片效果；amount 是傷害或回復量，招架與迴避省略。 */
export interface Effect {
  target_id: string;
  kind: EffectKind;
  amount?: number;
}

export interface Update {
  /** fight 是關卡進行中，rest 是整備點，over 是這趟結束。 */
  phase: "fight" | "rest" | "over";
  floor: number;
  tick: number;
  /** 這趟結束（回城或全滅）。 */
  ended: boolean;
  /** 只在 ended 時有意義：true 是回城（含撤退），false 是全滅。 */
  victory: boolean;
  /** 這趟以撤退結束的原因：隊長下令、關卡超過時限、全員離線過久；其他結束方式省略。 */
  retreat?: "order" | "timeout" | "deserted";
  /** 連續推進進行中；只在 phase 是 fight 時出現。 */
  advancing?: boolean;
  fighters: Fighter[];
  lines: Line[];
  /** 分出勝負後附上。 */
  settlement?: Settlement;
  /** 全隊整趟的戰後統計，這趟結束後附上。 */
  stats?: Stat[];
}

/** 戰鬥結束後角色取得與變化的內容。 */
export interface Settlement {
  /** false 代表保存失敗，其他欄位沒有意義。 */
  saved: boolean;
  exp: number;
  coins: number;
  items: { name: string; quantity: number }[];
  /** 這場消耗的道具。 */
  used: { name: string; quantity: number }[];
  proficiency: number;
  /** 鍛造熟練度；舊資料沒有這個欄位。 */
  forging?: number;
  level: number;
  levels_gained: number;
  points_gained: number;
  unlocked: string[];
  /** 這次碎裂的武器名稱。 */
  broken?: string[];
  /** 全滅時失去的本趟晶幣與素材。 */
  lost_coins?: number;
  lost_items?: { name: string; quantity: number }[];
}

export interface Snapshot extends Update {
  style: string;
  styles: Option[];
  /** 自己角色的 ID。 */
  you: string;
}

export type BattleMode = "attack" | "defend";
