// 城鎮工坊的製作與命名鑄劍。
import { type CraftRow, craftReason, craftRows, namingText } from "./craft.ts";
import { actionButton, byId, card, fillCards, setReason } from "./dom.ts";
import type { Character, Recipes } from "./protocol.ts";

/** 輸入中的武器名稱，重畫時保留。 */
const names = new Map<string, string>();

type Craft = (recipeId: string, name: string) => void;

/** 畫出配方卡片：一般配方在「製作」，要取名的武器在「鑄劍」。 */
export function renderCraft(recipes: Recipes | null, c: Character, busy: boolean, onCraft: Craft): void {
  byId("craft-status").textContent = `持有晶幣 ${c.coins}・鍛造熟練度 ${recipes?.forging ?? c.forging ?? 0}`;
  byId("craft-naming").textContent = recipes ? namingText(recipes.naming) : "";
  const rows = recipes ? craftRows(recipes.recipes, c.coins) : [];
  const maxLength = recipes?.naming.max_length ?? 12;
  const empty = recipes ? "目前沒有配方" : "讀取配方中…";
  for (const [id, named] of [["craft-list", false], ["named-list", true]] as const) {
    const cards = rows.filter((row) => row.named === named).map((row) => craftCard(row, maxLength, busy, onCraft));
    fillCards(id, cards, empty);
  }
}

function craftCard(row: CraftRow, maxLength: number, busy: boolean, onCraft: Craft): HTMLElement {
  const input = row.named ? document.createElement("input") : null;
  const name = () => input?.value.trim() ?? "";
  const button = actionButton(row.named ? "鑄造" : "製作", () => onCraft(row.key, name()));
  const item = card(row.title, row.details, input ? [input, button] : [button]);
  const refresh = (): void => {
    const reason = craftReason(row, name());
    button.disabled = busy || reason !== "";
    setReason(item, reason);
  };
  if (input) {
    input.type = "text";
    input.value = names.get(row.key) ?? "";
    input.placeholder = "武器名稱";
    input.maxLength = maxLength;
    input.setAttribute("aria-label", `${row.title} 的名稱`);
    input.addEventListener("input", () => {
      names.set(row.key, input.value);
      refresh();
    });
  }
  refresh();
  return item;
}
