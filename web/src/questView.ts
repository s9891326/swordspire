// 大廳的新手引導與任務頁面。
import { byId, make } from "./dom.ts";
import type { Quest } from "./protocol.ts";
import { currentGuide, type QuestRow, questRows } from "./quests.ts";

/** 畫出任務頁與大廳上方的新手引導。 */
export function renderQuests(quests: Quest[], busy: boolean, onClaim: (questId: string) => void): void {
  const rows = questRows(quests);
  byId("quest-list").replaceChildren(
    ...(rows.length === 0 ? [make("li", "empty", "目前沒有任務")] : rows.map((row) => questItem(row, busy, onClaim))),
  );
  const guide = currentGuide(quests);
  byId("guide").hidden = guide === null;
  byId("guide-list").replaceChildren(...(guide ? [questItem(guide, busy, onClaim)] : []));
}

function questItem(row: QuestRow, busy: boolean, onClaim: (questId: string) => void): HTMLElement {
  const item = make("li", "equipment", "");
  const label = make("span", "", row.title);
  label.append(make("small", "recipe-cost", row.description), make("small", "recipe-cost", row.detail));
  item.append(label);
  if (row.ready) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = "領獎";
    button.disabled = busy;
    button.addEventListener("click", () => onClaim(row.key));
    item.append(button);
  }
  return item;
}
