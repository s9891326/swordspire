// 把共用的頁面調整成靜態版（WEB-04）：收起用不到的功能，改寫提到伺服器與其他玩家的文字。
import { byId } from "../dom.ts";

/** 靜態版尚未支援或不需要的部分。 */
const HIDDEN = ["username", "logout", "party-public-row", "party-search", "party-list"];

const TEXT: Record<string, string> = {
  "tab-town-ranks": "紀錄",
  "rank-title": "個人紀錄",
  "first-clear-title": "首次通過樓層 BOSS",
  "rank-hint": "自己最好的 50 趟，依通過的最高關排名，同關較早達成者在前。滑鼠移到某一列可看那一趟的隊員與武器。",
  "first-clear-hint": "自己第一次通過每個 BOSS 關的時間與隊員。",
  "friend-add": "加入好友",
  "friend-outgoing-title": "等待對方加入",
  "title-hint": "達成成就後可以把稱號掛在名字旁；稱號不影響能力。",
};

/** 需在綁定頁面操作之前呼叫。 */
export function adaptPage(): void {
  for (const id of HIDDEN) byId(id).hidden = true;
  for (const [id, text] of Object.entries(TEXT)) byId(id).textContent = text;
  byId("save-menu").hidden = false;
  const input = byId<HTMLInputElement>("friend-name");
  input.maxLength = 80; // 好友碼 52 字，容許夾帶空白
  input.previousSibling?.replaceWith("朋友的好友碼 ");
}
