import assert from "node:assert/strict";
import { test } from "node:test";
import { nearestEnabled, tabForKey } from "../src/keys.ts";

test("分頁列以方向鍵循環、Home 與 End 跳到頭尾", () => {
  const cases: [string, number, number | null][] = [
    ["ArrowRight", 0, 1],
    ["ArrowRight", 4, 0],
    ["ArrowDown", 1, 2],
    ["ArrowLeft", 0, 4],
    ["ArrowUp", 3, 2],
    ["Home", 3, 0],
    ["End", 1, 4],
    ["Enter", 1, null],
    ["Tab", 1, null],
  ];
  for (const [key, index, want] of cases) assert.equal(tabForKey(key, index, 5), want, `${key} @${index}`);
});

test("重畫後焦點放到最近的可用控制項", () => {
  const cases: [number, boolean[], number | null][] = [
    [1, [true, true, true], 1],
    [1, [true, false, true], 2],
    [2, [true, false, false], 0],
    [5, [true, true], 1],
    [0, [false, false], null],
    [0, [], null],
  ];
  for (const [index, enabled, want] of cases) assert.equal(nearestEnabled(index, enabled), want, `${index} ${enabled}`);
});
