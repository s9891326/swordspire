import assert from "node:assert/strict";
import { test } from "node:test";
import type { Character, ShopItem } from "../src/protocol.ts";
import { buyRows, RequestIds, sellRows } from "../src/shop.ts";

const stock: ShopItem[] = [
  { id: "healing_potion", name: "回復藥水", kind: "consumable", price: 30 },
  { id: "iron_sword", name: "鐵製單手劍", kind: "equipment", slot: "main_hand", price: 120 },
];

function hero(coins: number): Character {
  return {
    coins,
    items: [
      { id: "healing_potion", name: "回復藥水", kind: "consumable", quantity: 3, sell_price: 10 },
      { id: "wolf_fang", name: "灰狼獠牙", kind: "material", quantity: 1, sell_price: 6 },
      { id: "junk", name: "雜物", kind: "material", quantity: 2, sell_price: 0 },
    ],
    equipment: [
      { id: 1, item: { id: "iron_sword", name: "鐵製單手劍" }, kind: "main_hand", slot: "main_hand", attack: 8, defense: 0, strength: 0, agility: 0, enhance: 0, durability: 100, max_durability: 100, sell_price: 40 },
      { id: 2, item: { id: "iron_sword", name: "鐵製單手劍" }, kind: "main_hand", slot: "", attack: 8, defense: 0, strength: 0, agility: 0, enhance: 0, durability: 90, max_durability: 100, sell_price: 40 },
    ],
  } as unknown as Character;
}

test("買不起的商品停用買入按鈕並標示差額", () => {
  const rows = buyRows(stock, hero(50));
  assert.equal(rows[0]?.text, "回復藥水（消耗品）・30 晶幣");
  assert.deepEqual(rows[0]?.actions, [{ label: "買 1", quantity: 1, disabled: false }]);
  assert.equal(rows[1]?.text, "鐵製單手劍（裝備）・120 晶幣・還差 70 晶幣");
  assert.equal(rows[1]?.actions[0]?.disabled, true);
  // 剛好買得起。
  assert.equal(buyRows(stock, hero(120))[1]?.actions[0]?.disabled, false);
});

test("可賣的列表：不收購的與穿著的裝備不列出", () => {
  const rows = sellRows(hero(0));
  assert.deepEqual(
    rows.map((r) => r.key),
    ["healing_potion", "wolf_fang", "2"],
  );
  assert.deepEqual(
    rows[0]?.actions.map((a) => [a.label, a.quantity]),
    [
      ["賣 1", 1],
      ["賣全部", 3],
    ],
  );
  assert.equal(rows[1]?.actions.length, 1);
  assert.equal(rows[2]?.equipmentId, 2);
  assert.match(rows[2]?.text ?? "", /［背包］鐵製單手劍.*耐久 90\/100・40 晶幣/);
});

test("請求編號：同一動作重試沿用，伺服器回應後換新", () => {
  let n = 0;
  const ids = new RequestIds(() => `id-${++n}`);
  assert.equal(ids.next("buy:a:1"), "id-1");
  assert.equal(ids.next("buy:a:1"), "id-1"); // 連線中斷後重試
  assert.equal(ids.next("buy:b:1"), "id-2"); // 改成別的動作
  assert.equal(ids.next("buy:b:1"), "id-2");
  ids.settled();
  assert.equal(ids.next("buy:b:1"), "id-3");
});
