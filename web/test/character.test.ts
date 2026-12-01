import assert from "node:assert/strict";
import { test } from "node:test";
import { itemsText, levelText, settlementLines, skillText } from "../src/character.ts";
import type { Character, Settlement } from "../src/protocol.ts";

const settlement: Settlement = {
  saved: true,
  exp: 20,
  coins: 12,
  items: [{ name: "狼皮", quantity: 1 }],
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
  assert.equal(itemsText(c), "晶幣 24・素材：無");
  const skill = { id: "triple_thrust", name: "三連突刺", unlock_at: 20, unlocked: false };
  assert.equal(skillText(skill, 15), "三連突刺（熟練度 15/20）");
  assert.equal(skillText({ ...skill, unlocked: true }, 25), "三連突刺");
});
