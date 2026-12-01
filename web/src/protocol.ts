// 伺服器訊息格式，欄位定義以 internal/battle/message.go 為準。

export interface Option {
  id: string;
  name: string;
}

/** GET /api/battle/options 的回應。 */
export interface Catalog {
  weapons: Option[];
  styles: Option[];
  tick_ms: number;
}

export interface Act {
  skill_id?: string;
  name: string;
  telegraph?: string;
  /** 範圍攻擊沒有目標。 */
  target_id?: string;
  impact_tick: number;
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
  mode?: string;
  action?: Act;
}

export type Category = "ally" | "enemy" | "warning" | "system";

export interface Line {
  seq: number;
  tick: number;
  category: Category;
  text: string;
}

export interface Update {
  tick: number;
  ended: boolean;
  victory: boolean;
  fighters: Fighter[];
  lines: Line[];
}

export interface Snapshot extends Update {
  style: string;
  styles: Option[];
  floor: number;
}

export type ServerMessage =
  | { type: "battle.snapshot"; data: Snapshot }
  | { type: "battle.events"; data: Update }
  | { type: "error"; seq?: number; data: { code: string; message: string } };
