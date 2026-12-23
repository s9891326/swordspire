import assert from "node:assert/strict";
import { test } from "node:test";
import { markLeft, remember, RESUME_MS, takeResume } from "../src/static/resume.ts";

function memory() {
  const values = new Map<string, string>();
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => void values.set(key, value),
    removeItem: (key: string) => void values.delete(key),
  };
}

test("時限內重新整理可以接回，而且只接回一次", () => {
  const store = memory();
  remember(store, "ABC234");
  markLeft(store, 1000);
  assert.equal(takeResume(store, 1000 + RESUME_MS - 1), "ABC234");
  assert.equal(takeResume(store, 1000), "");
});

test("超過時限或爬塔已結束時不接回", () => {
  const store = memory();
  remember(store, "ABC234");
  markLeft(store, 1000);
  assert.equal(takeResume(store, 1000 + RESUME_MS), "");
  remember(store, "ABC234");
  remember(store, "");
  markLeft(store, 1000);
  assert.equal(takeResume(store, 1000), "");
});

test("沒有記下離開時間時仍試著接回", () => {
  const store = memory();
  remember(store, "ABC234");
  assert.equal(takeResume(store, 5000), "ABC234");
});
