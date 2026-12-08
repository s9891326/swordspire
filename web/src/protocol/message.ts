// 伺服器訊息格式，欄位定義以 internal/battle/message.go 為準。

import type { Snapshot, Update } from "./battle.ts";
import type { PartyState, PartySummary } from "./party.ts";
import type { Intermission } from "./rest.ts";
import type { Chat, Invitation } from "./social.ts";

export type ServerMessage =
  | { type: "friend.invitation"; data: Invitation }
  | { type: "friend.invited"; data: { name: string; created?: boolean } }
  | { type: "friend.changed"; data: Record<string, never> }
  | { type: "chat.messages"; data: Chat }
  | { type: "party.state"; data: PartyState }
  | { type: "party.list"; data: { floor: number; parties: PartySummary[] } }
  | { type: "battle.snapshot"; data: Snapshot }
  | { type: "battle.events"; data: Update }
  | { type: "run.intermission"; data: Intermission }
  | { type: "error"; seq?: number; data: { code: string; message: string } };
