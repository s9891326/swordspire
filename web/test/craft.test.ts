import assert from "node:assert/strict";
import { test } from "node:test";
import { equipmentLabel } from "../src/character.ts";
import { craftRows, forgedText, qualityText } from "../src/craft.ts";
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
  named: true,
  can_craft: false,
};

const potion: Recipe = {
  id: "craft_healing_potion",
  item: { id: "healing_potion", name: "回復藥水" },
  kind: "consumable",
  rarity: "common",
  quantity: 2,
  coins: 12,
  named: false,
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
    text: "鐵製單手劍・命名鑄造",
    cost: "灰狼獠牙 3/3、岩甲蟲殼 1/2、60 晶幣",
    canCraft: false,
    named: true,
  });
  assert.deepEqual(b, { key: "craft_healing_potion", text: "回復藥水 ×2", cost: "灰狼獠牙 3/1、12 晶幣", canCraft: true, named: false });
});

test("裝備名稱只在品質不是 100% 時標示", () => {
  const base = {
    id: 1, item: { id: "iron_sword", name: "鐵製單手劍" }, kind: "main_hand", slot: "", attack: 9, defense: 0, strength: 0,
    agility: 0, enhance: 0, sell_price: 40,
  } as Equipment;
  assert.match(equipmentLabel({ ...base, quality: 115 }), /鐵製單手劍・品質 115%・攻擊 \+9/);
  assert.doesNotMatch(equipmentLabel({ ...base, quality: 100 }), /品質/);
  assert.doesNotMatch(equipmentLabel(base), /品質/);
});

test("命名鑄造的武器顯示名字與攻擊百分比，結果列出三項能力值", () => {
  const forged = {
    id: 1, item: { id: "iron_sword", name: "鐵製單手劍" }, kind: "main_hand", slot: "", attack: 12, defense: 0, strength: 0,
    agility: 0, enhance: 1, sell_price: 40, forged: { name: "晨星", attack_pct: 150, strength_pct: 60, agility_pct: 99 },
  } as Equipment;
  assert.equal(equipmentLabel(forged), "［背包］「晨星」（鐵製單手劍・攻擊 150%） +1・攻擊 +12");
  assert.equal(forgedText(forged), "鑄成「晨星」（鐵製單手劍）：攻擊 12（150%）、力量 0（60%）、敏捷 0（99%）");
});
