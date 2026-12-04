// 城鎮的製作頁面。
import { byId, make } from "./dom.ts";
import { type CraftRow, craftRows, namingText } from "./craft.ts";
import type { Character, Recipes } from "./protocol.ts";

/** 輸入中的武器名稱，重畫時保留。 */
const names = new Map<string, string>();

/** 畫出製作頁：每條配方一列，可製作的才有按鈕；武器要先取名。 */
export function renderCraft(
  recipes: Recipes | null,
  c: Character,
  busy: boolean,
  onCraft: (recipeId: string, name: string) => void,
): void {
  byId("craft-status").textContent = `持有晶幣 ${c.coins}・鍛造熟練度 ${recipes?.forging ?? c.forging ?? 0}`;
  byId("craft-naming").textContent = recipes ? namingText(recipes.naming) : "";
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
      button.textContent = row.named ? "鑄造" : "製作";
      const name = () => (row.named ? (names.get(row.key) ?? "").trim() : "");
      const refresh = (): void => {
        button.disabled = busy || !row.canCraft || (row.named && name() === "");
      };
      if (row.named) {
        const input = document.createElement("input");
        input.type = "text";
        input.value = names.get(row.key) ?? "";
        input.placeholder = "武器名稱";
        input.maxLength = recipes?.naming.max_length ?? 12;
        input.setAttribute("aria-label", `${row.text} 的名稱`);
        input.addEventListener("input", () => {
          names.set(row.key, input.value);
          refresh();
        });
        item.append(input);
      }
      button.addEventListener("click", () => onCraft(row.key, name()));
      refresh();
      item.append(button);
      return item;
    }),
  );
}
