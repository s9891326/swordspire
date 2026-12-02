import assert from "node:assert/strict";
import { test } from "node:test";
import type { Character, Equipment } from "../src/protocol.ts";
import { damaged, durabilityText, repairAllCost, salvageText } from "../src/upkeep.ts";

const base: Equipment = {
  id: 1,
  item: { id: "iron_rapier", name: "鐵製細劍" },
  kind: "main_hand",
  slot: "main_hand",
  attack: 8,
  defense: 0,
  strength: 0,
  agility: 0,
  enhance: 0,
  durability: 240,
  max_durability: 240,
  sell_price: 40,
  repair_cost: 0,
  salvage: [],
};

const hurt: Equipment = { ...base, id: 2, slot: "", durability: 100, repair_cost: 140, salvage: [{ item: { id: "wolf_fang", name: "灰狼獠牙" }, quantity: 1 }, { item: { id: "boar_tusk", name: "荊棘野豬獠牙" }, quantity: 1 }] };
const character = { coins: 200, equipment: [base, hurt, { ...base, id: 3, repair_cost: 20 }] } as Character;

test("有損耗的裝備與全部修理的費用", () => {
  assert.deepEqual(damaged(character).map((e) => e.id), [2, 3]);
  assert.equal(repairAllCost(character), 160);
  assert.equal(repairAllCost({ ...character, equipment: [base] }), 0);
});

test("耐久說明標出損壞", () => {
  assert.equal(durabilityText(hurt), "耐久 100/240");
  assert.equal(durabilityText({ ...hurt, durability: 0 }), "耐久 0/240（損壞）");
});

test("分解可得的素材說明", () => {
  assert.equal(salvageText(hurt), "灰狼獠牙 ×1、荊棘野豬獠牙 ×1");
  assert.equal(salvageText(base), "");
  assert.equal(salvageText({ ...base, salvage: undefined }), "");
});
