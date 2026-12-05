// 大廳的新手引導與任務頁面。
import { actionButton, byId, card, fillCards } from "./dom.ts";
import type { Quest } from "./protocol.ts";
import { currentGuide, type QuestRow, questSections } from "./quests.ts";

/** 畫出任務頁與大廳上方的新手引導。 */
export function renderQuests(quests: Quest[], busy: boolean, onClaim: (questId: string) => void): void {
  const sections = questSections(quests);
  const cards = (rows: QuestRow[]) => rows.map((row) => questCard(row, busy, onClaim));
  fillCards("quest-pending", cards(sections.pending), "沒有未完成的任務");
  fillCards("quest-done", cards(sections.done), "還沒有已完成的任務");
  const guide = currentGuide(quests);
  byId("guide").hidden = guide === null;
  byId("guide-list").replaceChildren(...(guide ? [questCard(guide, busy, onClaim)] : []));
}

function questCard(row: QuestRow, busy: boolean, onClaim: (questId: string) => void): HTMLElement {
  const controls = row.ready ? [actionButton("領獎", () => onClaim(row.key), busy)] : [];
  return card(row.title, [row.description, row.detail], controls);
}
