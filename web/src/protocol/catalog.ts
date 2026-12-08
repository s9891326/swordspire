// 關卡選單與開打前資訊。

export interface Option {
  id: string;
  name: string;
}

/** 建立角色畫面的一張武器卡片，欄位定義以 internal/gateway/catalog.go 為準。 */
export interface WeaponOption extends Option {
  description: string;
  /** 普通攻擊速度，依前搖加硬直分級。 */
  speed: "fast" | "medium" | "slow";
  /** 成功率最高的自動防禦動作。 */
  defense: "parry" | "dodge" | "block";
  first_skill: string;
}

/** GET /api/battle/options 的回應。 */
export interface Catalog {
  weapons: WeaponOption[];
  styles: Option[];
  tick_ms: number;
  /** 自動補給可選的 HP 百分比門檻，不含「關閉」。 */
  refill_percents: number[];
  /** 塔的結構；畫面用它把全塔序號換算成層與關。 */
  tower: { layers: number; stages_per_layer: number; boss_every: number; layer_info?: { name: string; description: string }[] };
  /** 整備點「連續推進」最多打的關數。 */
  advance_stages: number;
  /** 所有可能當起始關的關卡資訊。 */
  start_stages: StagePreview[];
  /** 開放中的限時活動魔王；活動期間外省略。 */
  event?: StagePreview;
}

/** 一關開打前的資訊，欄位定義以 internal/battle/preview.go 為準。 */
export interface StagePreview {
  /** 全塔序號。 */
  floor: number;
  boss: boolean;
  monsters: { name: string; count: number; weaknesses: ("slash" | "pierce" | "blunt")[]; drops: string[] }[];
}
