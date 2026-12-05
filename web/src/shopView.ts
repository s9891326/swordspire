// 城鎮的商店頁面。
import { num } from "./format.ts";
import { actionButton, byId, card, fillCards } from "./dom.ts";
import type { Character, ShopItem } from "./protocol.ts";
import { buyRows, type ShopRow, sellRows } from "./shop.ts";

export interface ShopActions {
  buy(itemId: string, quantity: number): void;
  sell(key: string, quantity: number, equipmentId?: number): void;
}

/** 畫出商店：先是可買的，再是可賣的。 */
export function renderShop(stock: ShopItem[], c: Character, busy: boolean, actions: ShopActions): void {
  byId("shop-coins").textContent = `持有晶幣 ${num(c.coins)}`;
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
  const cards = rows.map((row) => {
    const buttons = row.actions.map((action) =>
      actionButton(action.label, () => onClick(row, action.quantity), busy || action.disabled === true),
    );
    return card(row.title, row.details, buttons, row.reason);
  });
  fillCards(id, cards, empty);
}
