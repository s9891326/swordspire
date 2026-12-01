// 組隊的顯示規則與文字：不碰 DOM 與網路，供單元測試。權限與準備狀態一律由伺服器判定。
import type { Party, PartyState, PartySummary } from "./protocol.ts";

export type Member = Party["members"][number];

export function self(party: Party): Member | undefined {
  return party.members.find((m) => m.id === party.you);
}

export function isLeader(party: Party): boolean {
  return self(party)?.leader === true;
}

/** 隊長在全員準備後才能出發。 */
export function canDepart(party: Party): boolean {
  return isLeader(party) && party.members.every((m) => m.ready);
}

export function memberText(m: Member): string {
  const tags = [m.leader ? "隊長" : "", m.ready ? "已準備" : "未準備"].filter(Boolean);
  return `${m.name}・等級 ${m.level}・${m.weapon}（${tags.join("、")}）`;
}

export function titleText(party: Party): string {
  return `邀請碼 ${party.code}・${party.public ? "公開隊伍" : "私人隊伍"}`;
}

export function summaryText(s: PartySummary): string {
  return `${s.leader} 的隊伍・起始第 ${s.floor} 層・${s.members}/${s.max} 人`;
}

/** 隊伍狀態改變時要顯示的提示；一般變更不提示。 */
export function reasonText(state: PartyState): string {
  switch (state.reason) {
    case "kicked":
      return "你已被移出隊伍。";
    case "departed":
      return "隊伍出發！多人戰鬥尚未開放。";
    default:
      return "";
  }
}
