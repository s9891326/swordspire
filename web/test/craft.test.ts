import assert from "node:assert/strict";
import { test } from "node:test";
import { equipmentLabel } from "../src/character.ts";
import { craftRows, qualityText } from "../src/craft.ts";
import type { Equipment, Recipe } from "../src/protocol.ts";

const sword: Recipe = {
  id: "craft_iron_sword",
  item: { id: "iron_sword", name: "鐵製單手劍" },
  kind: "equipment",
  slot: "main_hand",
  rarity: "common",
  quantity: 1,
  coins: 60,
  materials: [
    { item: { id: "wolf_fang", name: "灰狼獠牙" }, quantity: 3, owned: 3 },
    { item: { id: "beetle_shell", name: "岩甲蟲殼" }, quantity: 2, owned: 1 },
  ],
  quality: { min: 85, max: 115, base_min: 85 },
  can_craft: false,
};

const potion: Recipe = {
  id: "craft_healing_potion",
  item: { id: "healing_potion", name: "回復藥水" },
  kind: "consumable",
  rarity: "common",
  quantity: 2,
  coins: 12,
  materials: [{ item: { id: "wolf_fang", name: "灰狼獠牙" }, quantity: 1, owned: 3 }],
  can_craft: true,
};

test("品質範圍：熟練度提高下限時標出加成", () => {
  assert.equal(qualityText({ min: 85, max: 115, base_min: 85 }), "品質 85%～115%");
  assert.equal(qualityText({ min: 95, max: 115, base_min: 85 }), "品質 95%～115%（熟練度＋10）");
});

test("配方列表：顯示素材持有量與品質，不可製作的照樣列出", () => {
  const [a, b] = craftRows([sword, potion]);
  assert.deepEqual(a, {
    key: "craft_iron_sword",
    text: "鐵製單手劍・品質 85%～115%",
    cost: "灰狼獠牙 3/3、岩甲蟲殼 1/2、60 晶幣",
    canCraft: false,
  });
  assert.deepEqual(b, { key: "craft_healing_potion", text: "回復藥水 ×2", cost: "灰狼獠牙 3/1、12 晶幣", canCraft: true });
});

test("裝備名稱只在品質不是 100% 時標示", () => {
  const base = {
    id: 1, item: { id: "iron_sword", name: "鐵製單手劍" }, kind: "main_hand", slot: "", attack: 9, defense: 0, strength: 0,
    agility: 0, enhance: 0, durability: 276, max_durability: 276, sell_price: 40,
  } as Equipment;
  assert.match(equipmentLabel({ ...base, quality: 115 }), /鐵製單手劍・品質 115%・攻擊 \+9/);
  assert.doesNotMatch(equipmentLabel({ ...base, quality: 100 }), /品質/);
  assert.doesNotMatch(equipmentLabel(base), /品質/);
});
