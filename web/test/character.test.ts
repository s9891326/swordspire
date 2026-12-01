import assert from "node:assert/strict";
import { test } from "node:test";
import { equipmentRows, itemsText, levelText, settlementLines, skillText } from "../src/character.ts";
import type { Character, Settlement } from "../src/protocol.ts";

const settlement: Settlement = {
  saved: true,
  exp: 20,
  coins: 12,
  items: [{ name: "狼皮", quantity: 1 }],
  used: [],
  proficiency: 15,
  level: 1,
  levels_gained: 0,
  points_gained: 0,
  unlocked: [],
};

test("結算列出收穫", () => {
  assert.deepEqual(settlementLines(settlement), ["經驗 +20・晶幣 +12・狼皮 ×1", "武器熟練度 +15"]);
});

test("升級與解鎖劍技另起一行", () => {
  const lines = settlementLines({ ...settlement, level: 2, levels_gained: 1, points_gained: 3, unlocked: ["三連突刺"] });
  assert.deepEqual(lines.slice(2), ["升到 2 級！獲得 3 點屬性點", "解鎖劍技：三連突刺"]);
});

test("保存失敗時不顯示收穫", () => {
  assert.deepEqual(settlementLines({ ...settlement, saved: false }), ["結算存檔失敗，這場的收穫沒有保存。"]);
});

test("角色狀態文字", () => {
  const c = { level: 3, exp: 5, exp_next: 140, coins: 24, items: [] } as unknown as Character;
  assert.equal(levelText(c), "等級 3・經驗 5/140");
  assert.equal(levelText({ ...c, exp_next: 0 }), "等級 3・已滿級");
  assert.equal(itemsText(c), "晶幣 24・道具：無");
  const skill = { id: "triple_thrust", name: "三連突刺", unlock_at: 20, unlocked: false };
  assert.equal(skillText(skill, 15), "三連突刺（熟練度 15/20）");
  assert.equal(skillText({ ...skill, unlocked: true }, 25), "三連突刺");
});

test("結算列出消耗的道具", () => {
  const lines = settlementLines({ ...settlement, used: [{ name: "回復藥水", quantity: 2 }] });
  assert.equal(lines.at(-1), "消耗：回復藥水 ×2");
});

test("裝備列表與可用操作", () => {
  const base = { attack: 0, defense: 0, strength: 0, agility: 0, enhance: 0, durability: 60, max_durability: 60 };
  const c = {
    equipment: [
      { ...base, id: 1, item: { id: "a", name: "護符" }, kind: "accessory", slot: "", strength: 2 },
      { ...base, id: 2, item: { id: "b", name: "護衣" }, kind: "body", slot: "body", defense: 2 },
      { ...base, id: 3, item: { id: "c", name: "細劍" }, kind: "main_hand", slot: "main_hand", attack: 8 },
    ],
  } as unknown as Character;
  assert.deepEqual(equipmentRows(c), [
    { id: 3, text: "［主手］細劍・攻擊 +8・耐久 60/60", actions: [] },
    { id: 2, text: "［身體］護衣・防禦 +2・耐久 60/60", actions: [{ label: "卸下", slot: "" }] },
    {
      id: 1,
      text: "［背包］護符・力量 +2・耐久 60/60",
      actions: [
        { label: "放到飾品一", slot: "accessory_1" },
        { label: "放到飾品二", slot: "accessory_2" },
      ],
    },
  ]);
});
