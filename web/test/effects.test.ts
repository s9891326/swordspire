// 卡片浮動效果與破綻倒數（UI-17）。
import assert from "node:assert/strict";
import { test } from "node:test";
import { floaterOf, floatersByTarget, isHurt, MAX_FLOATERS, stunText } from "../src/effects.ts";
import type { Effect, Line } from "../src/protocol.ts";

const line = (seq: number, effect?: Effect): Line => ({ seq, tick: seq, category: "ally", text: "戰報", ...(effect ? { effect } : {}) });

test("效果轉成浮動文字", () => {
  const cases: [Effect, string, boolean][] = [
    [{ target_id: "m1", kind: "damage", amount: 1234 }, "1,234", true],
    [{ target_id: "m1", kind: "critical", amount: 44 }, "暴擊 44", true],
    [{ target_id: "p1", kind: "blocked", amount: 5 }, "格擋 5", true],
    [{ target_id: "p1", kind: "heal", amount: 50 }, "+50", false],
    [{ target_id: "p1", kind: "parry" }, "招架", false],
    [{ target_id: "p1", kind: "dodge" }, "迴避", false],
  ];
  for (const [effect, text, hurt] of cases) {
    const f = floaterOf(effect);
    assert.equal(f.text, text, effect.kind);
    assert.equal(f.kind, effect.kind);
    assert.equal(isHurt(f), hurt, effect.kind);
  }
});

test("依參戰者分組，每人只留最新的幾個", () => {
  const hits = Array.from({ length: MAX_FLOATERS + 2 }, (_, i) => line(i + 1, { target_id: "m1", kind: "damage", amount: i + 1 }));
  const got = floatersByTarget([line(0), ...hits, line(99, { target_id: "p1", kind: "dodge" })]);
  assert.deepEqual([...got.keys()], ["m1", "p1"]);
  assert.deepEqual(got.get("m1")?.map((f) => f.text), ["3", "4", "5"]);
  assert.deepEqual(got.get("p1")?.map((f) => f.text), ["迴避"]);
  assert.equal(floatersByTarget([line(1)]).size, 0);
});

test("破綻與暈眩倒數，結束時歸零", () => {
  const anchor = { tick: 10, at: 1000 };
  const cases: [string, number | undefined, number, string][] = [
    ["broken", 20, 1000, "1.0 秒"],
    ["stunned", 20, 1500, "0.5 秒"],
    ["broken", 20, 2000, "0.0 秒"], // 剛好到結束 tick
    ["broken", 20, 2500, "0.0 秒"], // 超過也不顯示負數
    ["ready", 20, 1000, ""],
    ["broken", undefined, 1000, ""],
  ];
  for (const [phase, end, now, want] of cases) {
    const f = end === undefined ? { phase } : { phase, phase_end: end };
    assert.equal(stunText(f, anchor, now, 100), want, `${phase} ${end} @${now}`);
  }
});
