// 角色頁的「成就」分頁（WLD-08）。
import { achievementRows, unlockedSummary } from "./achievements.ts";
import { actionButton, byId, card, fillCards } from "./dom.ts";
import type { Achievements } from "./protocol.ts";

/** 畫出成就清單；還沒讀到時 data 是 null。 */
export function renderAchievements(data: Achievements | null, busy: boolean, onTitle: (achievementId: string) => void): void {
  byId("achievement-summary").textContent = data ? unlockedSummary(data) : "";
  const cards = (data ? achievementRows(data) : []).map((row) => {
    const action = row.action;
    return card(row.title, row.details, action ? [actionButton(action.label, () => onTitle(action.value), busy)] : []);
  });
  fillCards("achievement-list", cards, "讀取中…");
}
