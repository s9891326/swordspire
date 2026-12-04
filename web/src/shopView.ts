// 城鎮的商店頁面與選單分頁。
import { byId, make } from "./dom.ts";
import type { Character, ShopItem } from "./protocol.ts";
import { buyRows, type ShopRow, sellRows } from "./shop.ts";

export type TownTab = "pack" | "profile" | "shop" | "craft" | "enhance" | "upkeep" | "quests" | "party" | "depart";

const tabs: TownTab[] = ["pack", "profile", "shop", "craft", "enhance", "upkeep", "quests", "party", "depart"];

/** 切換城鎮選單的分頁。 */
export function showTab(tab: TownTab): void {
  for (const name of tabs) {
    byId(`town-${name}`).hidden = name !== tab;
    const button = document.querySelector<HTMLButtonElement>(`[data-tab="${name}"]`);
    button?.setAttribute("aria-selected", String(name === tab));
  }
}

export function bindTabs(onChange: (tab: TownTab) => void): void {
  for (const button of document.querySelectorAll<HTMLButtonElement>("[data-tab]")) {
    button.addEventListener("click", () => {
      const tab = button.dataset.tab as TownTab;
      showTab(tab);
      onChange(tab);
    });
  }
}

export interface ShopActions {
  buy(itemId: string, quantity: number): void;
  sell(key: string, quantity: number, equipmentId?: number): void;
}

/** 畫出商店：上半是可買的，下半是可賣的。 */
export function renderShop(stock: ShopItem[], c: Character, busy: boolean, actions: ShopActions): void {
  byId("shop-coins").textContent = `持有晶幣 ${c.coins}`;
  fill("shop-buy", buyRows(stock, c), busy, (row, quantity) => actions.buy(row.key, quantity), "商店目前沒有商品");
  fill("shop-sell", sellRows(c), busy, (row, quantity) => actions.sell(row.key, quantity, row.equipmentId), "沒有可賣的東西");
}

function fill(
  id: string,
  rows: ShopRow[],
  busy: boolean,
  onClick: (row: ShopRow, quantity: number) => void,
  empty: string,
): void {
  const list = byId(id);
  if (rows.length === 0) {
    list.replaceChildren(make("li", "empty", empty));
    return;
  }
  list.replaceChildren(
    ...rows.map((row) => {
      const item = make("li", "equipment", "");
      item.append(make("span", "", row.text));
      for (const action of row.actions) {
        const button = document.createElement("button");
        button.type = "button";
        button.textContent = action.label;
        button.disabled = busy || action.disabled === true;
        button.addEventListener("click", () => onClick(row, action.quantity));
        item.append(button);
      }
      return item;
    }),
  );
}
