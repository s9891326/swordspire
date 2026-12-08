// 隊伍狀態與隊伍列表。

import type { BattleMode } from "./battle.ts";

/** party.state 中的隊伍，欄位定義以 internal/party/party.go 為準。 */
export interface Party {
  code: string;
  /** 隊長設定的隊伍名稱與簡介。 */
  name: string;
  description: string;
  public: boolean;
  floor: number;
  /** 全員都解鎖、可選的起始關（全塔序號）。 */
  floors: number[];
  /** 自己的成員 ID。 */
  you: string;
  /** 戰鬥中只能轉移隊長與離開。 */
  in_battle: boolean;
  members: {
    id: string;
    name: string;
    level: number;
    weapon: string;
    mode: BattleMode;
    leader: boolean;
    offline: boolean;
  }[];
}

export interface PartyState {
  party: Party | null;
  reason?: "left" | "kicked" | "departed" | "returned";
}

export interface PartySummary {
  code: string;
  name: string;
  description: string;
  floor: number;
  leader: string;
  members: number;
  max: number;
}
