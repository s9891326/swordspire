import assert from "node:assert/strict";
import { test } from "node:test";
import { allStartStages, setTower, stageName } from "../src/tower.ts";

test("全塔序號換算成層與關", () => {
  setTower({ layers: 2, stages_per_layer: 100, boss_every: 10 });
  assert.equal(stageName(1), "第 1 層第 1 關");
  assert.equal(stageName(100), "第 1 層第 100 關");
  assert.equal(stageName(101), "第 2 層第 1 關");
  const starts = allStartStages();
  assert.equal(starts.length, 20);
  assert.deepEqual([starts[0], starts[1], starts[9], starts[10], starts[19]], [1, 11, 91, 101, 191]);
});
