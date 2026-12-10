import assert from "node:assert/strict";
import { test } from "node:test";
import { equipmentLabel } from "../src/character.ts";
import { craftReason, craftRows, forgedText, qualityText } from "../src/craft.ts";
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

test("配方卡片：材料與晶幣顯示持有／需要，不可製作的附原因", () => {
  const [a, b] = craftRows([sword, potion], 24);
  assert.deepEqual(a, {
    key: "craft_iron_sword",
    title: "鐵製單手劍",
    details: ["裝備・命名鑄造", "材料（持有／需要）：灰狼獠牙 3／3、岩甲蟲殼 1／2、晶幣 24／60"],
    canCraft: false,
    shortage: "還缺 岩甲蟲殼 1、晶幣 36",
    named: true,
  });
  assert.equal(b?.title, "回復藥水 ×2");
  assert.equal(b?.shortage, "");
});

test("武器配方沒取名時說明原因", () => {
  const [row] = craftRows([{ ...sword, can_craft: true, stats: ["攻擊 +8"] }], 100);
  assert.ok(row);
  assert.equal(row.details[1], "基礎：攻擊 +8");
  assert.equal(craftReason(row, "  "), "請先輸入武器名稱");
  assert.equal(craftReason(row, "晨星"), "");
  assert.equal(craftReason({ ...row, canCraft: false, shortage: "還缺 晶幣 1" }, "晨星"), "還缺 晶幣 1");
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

test("製作的裝備顯示製作者，其他裝備不顯示", () => {
  const base = {
    id: 1, item: { id: "iron_sword", name: "鐵製單手劍" }, kind: "main_hand", slot: "", attack: 9, defense: 0, strength: 0,
    agility: 0, enhance: 0, sell_price: 40,
  } as Equipment;
  assert.match(equipmentLabel({ ...base, maker: "桐生" }), /製作者 桐生/);
  assert.doesNotMatch(equipmentLabel(base), /製作者/);
});

test("命名鑄造的武器顯示名字與攻擊百分比，結果列出三項能力值", () => {
  const forged = {
    id: 1, item: { id: "iron_sword", name: "鐵製單手劍" }, kind: "main_hand", slot: "", attack: 12, defense: 0, strength: 0,
    agility: 0, enhance: 1, sell_price: 40, forged: { name: "晨星", attack_pct: 150, strength_pct: 60, agility_pct: 99 },
  } as Equipment;
  assert.equal(equipmentLabel(forged), "［背包］「晨星」（鐵製單手劍） +1・攻擊 +12");
  assert.equal(forgedText(forged), "鑄成「晨星」（鐵製單手劍）：攻擊 12（150%）、力量 0（60%）、敏捷 0（99%）");
});
