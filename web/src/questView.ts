// 大廳的新手引導與任務頁面。
import { actionButton, byId, card, fillCards } from "./dom.ts";
import type { Quest } from "./protocol.ts";
import { currentGuide, type QuestRow, questRows } from "./quests.ts";

/** 畫出任務頁與大廳上方的新手引導。 */
export function renderQuests(quests: Quest[], busy: boolean, onClaim: (questId: string) => void): void {
  fillCards("quest-list", questRows(quests).map((row) => questCard(row, busy, onClaim)), "目前沒有任務");
  const guide = currentGuide(quests);
  byId("guide").hidden = guide === null;
  byId("guide-list").replaceChildren(...(guide ? [questCard(guide, busy, onClaim)] : []));
}

function questCard(row: QuestRow, busy: boolean, onClaim: (questId: string) => void): HTMLElement {
  const controls = row.ready ? [actionButton("領獎", () => onClaim(row.key), busy)] : [];
  return card(row.title, [row.description, row.detail], controls);
}
