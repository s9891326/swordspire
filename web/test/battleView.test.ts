// 戰鬥畫面的敵人資訊與數字格式（UI-11）。
import assert from "node:assert/strict";
import { test } from "node:test";
import { num } from "../src/format.ts";
import type { Fighter } from "../src/protocol.ts";
import { cardFighters, lockText, monstersText, PLAYER_TEAM, strikeText, weaponText } from "../src/state.ts";

const fighter = (id: string, name: string, team: string, extra: Partial<Fighter> = {}): Fighter =>
  ({ id, name, team, hp: 10, max_hp: 10, sp: 0, max_sp: 0, phase: "ready", ...extra });

const hero = fighter("p1", "阿凱", PLAYER_TEAM);
const wolf = fighter("m1", "灰狼", "monsters");

test("數字加千分位", () => {
  assert.deepEqual([num(5), num(1234), num(-1234567)], ["5", "1,234", "-1,234,567"]);
});

test("鎖定對象：單體寫名字，範圍寫全體，沒出招時空白", () => {
  const act = { name: "撲咬", impact_tick: 5 };
  assert.equal(lockText({ ...wolf, action: { ...act, target_id: "p1" } }, [hero]), "鎖定 阿凱｜撲咬");
  assert.equal(lockText({ ...wolf, action: act }, [hero]), "鎖定 全體｜撲咬");
  assert.equal(lockText(wolf, [hero]), "");
});

test("最近行動：傷害、招架、迴避與多名目標", () => {
  const strike = { name: "撲咬", target_id: "p1", damage: 1200, outcome: "hit" as const };
  assert.equal(strikeText({ ...wolf, strike }, [hero]), "最近 撲咬 → 阿凱：1,200 傷害");
  assert.equal(strikeText({ ...wolf, strike: { ...strike, damage: 0, outcome: "parried" } }, [hero]), "最近 撲咬 → 阿凱：被招架");
  assert.equal(strikeText({ ...wolf, strike: { name: "橫掃", damage: 0, outcome: "dodged" } }, [hero]), "最近 橫掃 → 多名目標：被迴避");
  assert.equal(strikeText(wolf, [hero]), "");
});

test("出沒怪物同名合併，不含我方", () => {
  assert.equal(monstersText([hero, wolf, fighter("m2", "灰狼", "monsters"), fighter("m3", "哨兵", "monsters")]), "出沒：灰狼 ×2、哨兵");
  assert.equal(monstersText([hero]), "");
});

test("一關打完後保留最近行動（立即結算時只看得到結果）", () => {
  const strike = { name: "撲咬", damage: 1, outcome: "hit" as const };
  const battle = { phase: "rest", ended: false, fighters: [{ ...wolf, strike }] } as unknown as Parameters<typeof cardFighters>[0];
  assert.deepEqual(cardFighters(battle)[0]?.strike, strike);
});

test("玩家卡顯示武器耐久與碎裂", () => {
  const f = { id: "p1", name: "測試者", team: PLAYER_TEAM, hp: 1, max_hp: 1, sp: 0, max_sp: 0, phase: "ready" } as Fighter;
  assert.equal(weaponText(f), "");
  assert.equal(weaponText({ ...f, weapon: { name: "鐵製細劍", durability: 1700, max_durability: 1800, low: false } }), "鐵製細劍　耐久 1,700／1,800");
  assert.equal(weaponText({ ...f, weapon: { name: "鐵製細劍", durability: 100, max_durability: 1800, low: true } }), "鐵製細劍　耐久 100／1,800 ⚠");
  assert.equal(weaponText({ ...f, weapon: { name: "拳頭", durability: 0, max_durability: 0, low: false, broken: true } }), "拳頭（武器已碎裂）");
});
