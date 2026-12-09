// 整備點可換上的武器與副手：排序方式與每列的標籤（UI-21）。

import type { Spare } from "./protocol.ts";

export type SpareSort = "attack" | "defense" | "durability" | "name" | "acquired";

/** 排序選單的選項，第一個是預設。 */
export const spareSorts: { value: SpareSort; label: string }[] = [
  { value: "attack", label: "攻擊高到低" },
  { value: "defense", label: "防禦高到低" },
  { value: "durability", label: "耐久高到低" },
  { value: "name", label: "名稱" },
  { value: "acquired", label: "取得順序" },
];

export function isSpareSort(value: string | null): value is SpareSort {
  return spareSorts.some((s) => s.value === value);
}

const byName = (a: Spare, b: Spare) => a.name.localeCompare(b.name, "zh-Hant") || a.equipment_id - b.equipment_id;

const primary: Record<SpareSort, (a: Spare, b: Spare) => number> = {
  attack: (a, b) => b.attack - a.attack,
  defense: (a, b) => b.defense - a.defense,
  durability: (a, b) => b.durability - a.durability,
  name: () => 0,
  acquired: (a, b) => a.equipment_id - b.equipment_id,
};

/** 依排序方式排出新陣列；同值時依名稱、再依裝備編號。 */
export function sortSpares(spares: Spare[], sort: SpareSort): Spare[] {
  return [...spares].sort((a, b) => primary[sort](a, b) || byName(a, b));
}

/** 欄位與武器種類，例如「主手・雙手斧」。 */
export function spareTag(s: Spare): string {
  const slot = s.slot === "main_hand" ? "主手" : "副手";
  return s.weapon ? `${slot}・${s.weapon}` : slot;
}

/** 耐久欄；沒有耐久的裝備顯示「—」。 */
export function spareDurability(s: Spare): string {
  return s.max_durability > 0 ? `${s.durability}／${s.max_durability}` : "—";
}
