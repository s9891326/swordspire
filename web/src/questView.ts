// 大廳的新手引導與任務頁面。
import { storage } from "./app.ts";
import { actionButton, byId, card, fillCards } from "./dom.ts";
import { loadGuideOpen } from "./preference.ts";
import type { Quest } from "./protocol.ts";
import { currentGuide, guideOpenByDefault, guideSummary, type QuestRow, questSections } from "./quests.ts";

/** 第一次拿到引導任務時才套用展開狀態，之後由玩家決定。 */
let guideOpenApplied = false;

/** 畫出任務頁與大廳上方的新手引導。 */
export function renderQuests(quests: Quest[], busy: boolean, onClaim: (questId: string) => void): void {
  const sections = questSections(quests);
  const cards = (rows: QuestRow[]) => rows.map((row) => questCard(row, busy, onClaim));
  fillCards("quest-pending", cards(sections.pending), "沒有未完成的任務");
  fillCards("quest-done", cards(sections.done), "還沒有已完成的任務");
  const guide = currentGuide(quests);
  const details = byId<HTMLDetailsElement>("guide");
  details.hidden = guide === null;
  byId("guide-summary").textContent = guideSummary(quests);
  byId("guide-list").replaceChildren(...(guide ? [questCard(guide, busy, onClaim)] : []));
  if (guide && !guideOpenApplied) {
    guideOpenApplied = true;
    details.open = loadGuideOpen(storage, guideOpenByDefault(quests));
  }
}

function questCard(row: QuestRow, busy: boolean, onClaim: (questId: string) => void): HTMLElement {
  const controls = row.ready ? [actionButton("領獎", () => onClaim(row.key), busy)] : [];
  return card(row.title, [row.description, row.detail], controls);
}
