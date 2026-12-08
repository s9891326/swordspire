// 建立角色的武器卡片用詞（UI-19）。
import assert from "node:assert/strict";
import { test } from "node:test";
import type { WeaponOption } from "../src/protocol.ts";
import { weaponFacts } from "../src/weaponCards.ts";

const base: WeaponOption = { id: "rapier", name: "細劍", description: "輕快連刺", speed: "fast", defense: "dodge", first_skill: "流星突" };

test("武器卡片列出速度、防禦傾向與第一招", () => {
  const cases: [Partial<WeaponOption>, string[]][] = [
    [{}, ["普攻速度：快", "防禦傾向：迴避", "第一招：流星突"]],
    [{ speed: "medium", defense: "parry" }, ["普攻速度：中", "防禦傾向：招架", "第一招：流星突"]],
    [{ speed: "slow", defense: "block", first_skill: "裂地斬" }, ["普攻速度：慢", "防禦傾向：格擋", "第一招：裂地斬"]],
  ];
  for (const [patch, want] of cases) assert.deepEqual(weaponFacts({ ...base, ...patch }), want);
});
