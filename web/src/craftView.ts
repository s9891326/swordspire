// 城鎮的製作頁面。
import { byId, make } from "./dom.ts";
import { type CraftRow, craftRows } from "./craft.ts";
import type { Character, Recipes } from "./protocol.ts";

/** 畫出製作頁：每條配方一列，可製作的才有按鈕。 */
export function renderCraft(recipes: Recipes | null, c: Character, busy: boolean, onCraft: (recipeId: string) => void): void {
  byId("craft-status").textContent = `持有晶幣 ${c.coins}・鍛造熟練度 ${recipes?.forging ?? c.forging ?? 0}`;
  const list = byId("craft-list");
  const rows: CraftRow[] = recipes ? craftRows(recipes.recipes) : [];
  if (rows.length === 0) {
    list.replaceChildren(make("li", "empty", "目前沒有配方"));
    return;
  }
  list.replaceChildren(
    ...rows.map((row) => {
      const item = make("li", "equipment", "");
      const label = make("span", "", row.text);
      label.append(make("small", "recipe-cost", row.cost));
      item.append(label);
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = "製作";
      button.disabled = busy || !row.canCraft;
      button.addEventListener("click", () => onCraft(row.key));
      item.append(button);
      return item;
    }),
  );
}
