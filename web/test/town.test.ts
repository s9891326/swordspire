import assert from "node:assert/strict";
import { test } from "node:test";
import { skillRows } from "../src/character.ts";
import { loadGuideOpen, saveGuideOpen } from "../src/preference.ts";
import type { Character } from "../src/protocol.ts";
import { departNote, roleBar } from "../src/town.ts";

const hero = { name: "阿凱", weapon: { id: "sword", name: "單手劍" }, level: 3, exp: 5, exp_next: 140, coins: 24, unspent_points: 0 } as Character;

test("角色列：名稱、武器、等級、經驗、晶幣；有未分配點才標示", () => {
  assert.deepEqual(roleBar(hero), {
    title: "阿凱（單手劍）", level: "等級 3", exp: "經驗 5/140", expValue: 5, expMax: 140, coins: "晶幣 24", badge: "",
  });
  assert.equal(roleBar({ ...hero, unspent_points: 2 }).badge, "可分配 2 點");
  const full = roleBar({ ...hero, exp_next: 0 });
  assert.deepEqual([full.exp, full.expValue, full.expMax], ["已滿級", 1, 1]);
});

test("單人出戰停用時說明原因", () => {
  assert.match(departNote(true, true), /組隊中不能單人出戰/);
  assert.match(departNote(false, false), /尚未連線/);
  assert.match(departNote(true, false), /可直接出戰/);
});

test("劍技欄滿時裝上按鈕附原因", () => {
  const skill = { unlock_at: 0, unlocked: true };
  const c = { ...hero, proficiency: 0, skill_slots: 1, skills: [{ ...skill, id: "a", name: "甲", equipped: true }, { ...skill, id: "b", name: "乙", equipped: false }] } as Character;
  assert.deepEqual(skillRows(c).map((r) => r.reason), [undefined, "劍技欄已滿，先卸下一招"]);
});

test("新手引導收合狀態記在瀏覽器，讀不到時展開", () => {
  const saved = new Map<string, string>();
  const store = () => ({ getItem: (k: string) => saved.get(k) ?? null, setItem: (k: string, v: string) => void saved.set(k, v) });
  assert.equal(loadGuideOpen(store), true);
  saveGuideOpen(store, false);
  assert.equal(loadGuideOpen(store), false);
  const broken = () => {
    throw new Error("blocked");
  };
  assert.equal(loadGuideOpen(broken), true);
  saveGuideOpen(broken, false);
});
