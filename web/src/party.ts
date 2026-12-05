// 組隊的顯示規則與文字：不碰 DOM 與網路，供單元測試。權限與準備狀態一律由伺服器判定。
import type { Party, PartyState, PartySummary } from "./protocol.ts";
import { modeName } from "./state.ts";
import { destination } from "./tower.ts";

export type Member = Party["members"][number];

export function self(party: Party): Member | undefined {
  return party.members.find((m) => m.id === party.you);
}

export function isLeader(party: Party): boolean {
  return self(party)?.leader === true;
}

/** 隊長在城鎮、全員準備且至少一人自動戰鬥時才能出發。 */
export function canDepart(party: Party): boolean {
  return (
    isLeader(party) &&
    !party.in_battle &&
    party.members.every((m) => m.ready) &&
    party.members.some((m) => m.mode === "attack")
  );
}

export function memberText(m: Member): string {
  const status = m.offline ? "離線" : m.ready ? "已準備" : "未準備";
  const tags = [m.leader ? "隊長" : "", modeName(m.mode), status].filter(Boolean);
  return `${m.name}・等級 ${m.level}・${m.weapon}（${tags.join("、")}）`;
}

export function titleText(party: Party): string {
  const title = `邀請碼 ${party.code}・${party.public ? "公開隊伍" : "私人隊伍"}`;
  return party.in_battle ? `${title}・戰鬥中` : title;
}

export function summaryText(s: PartySummary): string {
  return `${s.leader} 的隊伍・${destination(s.floor)}・${s.members}/${s.max} 人`;
}

/** 隊伍狀態改變時要顯示的提示；出發與回城由戰鬥畫面呈現，不另外提示。 */
export function reasonText(state: PartyState): string {
  return state.reason === "kicked" ? "你已被移出隊伍。" : "";
}
