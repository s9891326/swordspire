import assert from "node:assert/strict";
import { test } from "node:test";
import { allStartStages, departLines, previewLines, progressName, setTower, stageName } from "../src/tower.ts";

test("全塔序號換算成層與關", () => {
  setTower({ layers: 2, stages_per_layer: 100, boss_every: 10 });
  assert.equal(stageName(1), "第 1 層第 1 關");
  assert.equal(stageName(100), "第 1 層第 100 關");
  assert.equal(stageName(101), "第 2 層第 1 關");
  const starts = allStartStages();
  assert.equal(starts.length, 20);
  assert.deepEqual([starts[0], starts[1], starts[9], starts[10], starts[19]], [1, 11, 91, 101, 191]);
});

test("進度與出發資訊", () => {
  setTower({ layers: 2, stages_per_layer: 100, boss_every: 10 });
  assert.equal(progressName(103), "第 2 層 第 3／100 關（共 2 層）");
  const stage = (floor: number, boss: boolean) => ({
    floor,
    boss,
    monsters: [{ name: "灰燼獵犬", count: 2, weaknesses: ["slash" as const], drops: [] }],
  });
  assert.deepEqual(previewLines("下一關", stage(110, true)), [
    "下一關：第 2 層第 10 關【BOSS】",
    "灰燼獵犬 ×2｜弱點：斬擊｜可能掉落：無",
  ]);
  const stages = [stage(1, false), stage(101, false)];
  assert.equal(departLines(stages, 1, 0).length, 3);
  assert.equal(departLines(stages, 1, 101).length, 6);
  assert.equal(departLines(stages, 101, 101).length, 3);
});
