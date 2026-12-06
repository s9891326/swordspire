// 城鎮版面的顯示規則：不碰 DOM，供單元測試。
import { num } from "./format.ts";
import type { Character } from "./protocol.ts";

export interface RoleBar {
  title: string;
  level: string;
  exp: string;
  /** 經驗條的目前值與上限；滿級時填滿。 */
  expValue: number;
  expMax: number;
  coins: string;
  /** 有未分配屬性點時的標示，否則是空字串。 */
  badge: string;
}

/** 城鎮頂部的精簡角色列。 */
export function roleBar(c: Character): RoleBar {
  const full = c.exp_next <= 0;
  return {
    title: `${c.name}（${c.unarmed ? "徒手・原用" : ""}${c.weapon.name}）`,
    level: `等級 ${c.level}`,
    // 無條件捨去，沒升級前不會顯示 100%。
    exp: full ? "已滿級" : `經驗 ${Math.floor((c.exp / c.exp_next) * 100)}%`,
    expValue: full ? 1 : c.exp,
    expMax: full ? 1 : c.exp_next,
    coins: `晶幣 ${num(c.coins)}`,
    badge: c.unspent_points > 0 ? `可分配 ${c.unspent_points} 點` : "",
  };
}

/** 單人出戰按鈕下方的說明；按鈕停用時說明原因。 */
export function departNote(connected: boolean, inParty: boolean): string {
  if (inParty) return "組隊中不能單人出戰，請由隊長在「組隊」區塊按「出發」。";
  if (!connected) return "尚未連線到伺服器，暫時不能出戰。";
  return "單人可直接出戰；要和朋友一起打請用「組隊」區塊。";
}
