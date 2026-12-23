// 組隊的顯示規則與文字：不碰 DOM 與網路，供單元測試。權限一律由伺服器判定。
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

/** 隊長在城鎮、沒有成員離線且至少一人自動戰鬥時就能出發，不需要先準備。 */
export function canDepart(party: Party): boolean {
  return (
    isLeader(party) &&
    !party.in_battle &&
    party.members.every((m) => !m.offline) &&
    party.members.some((m) => m.mode === "attack")
  );
}

export function memberText(m: Member): string {
  const tags = [m.leader ? "隊長" : "", modeName(m.mode), m.offline ? "離線" : ""].filter(Boolean);
  return `${m.name}・等級 ${m.level}・${m.weapon}（${tags.join("、")}）`;
}

export function titleText(party: Party): string {
  const title = `邀請碼 ${party.code}・${party.public ? "公開隊伍" : "私人隊伍"}`;
  return party.in_battle ? `${title}・戰鬥中` : title;
}

export function summaryText(s: PartySummary): string {
  return `隊長 ${s.leader}・${destination(s.floor)}・${s.members}/${s.max} 人`;
}

/** 隊伍是否因為隊長離開或斷線而結束；只有靜態版會發生。 */
export function hostGone(state: PartyState): boolean {
  return state.party === null && (state.reason === "lost" || state.reason === "disbanded");
}

/** 隊伍狀態改變時要顯示的提示；出發與回城由戰鬥畫面呈現，不另外提示。 */
export function reasonText(state: PartyState): string {
  switch (state.reason) {
    case "kicked":
      return "你已被移出隊伍。";
    case "disbanded":
      return "隊長離開，隊伍已解散。";
    case "lost":
      return "和隊長的連線中斷，已回到自己的城鎮。";
    default:
      return "";
  }
}
