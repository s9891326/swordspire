import assert from "node:assert/strict";
import { test } from "node:test";
import { allStartStages, departLines, destination, layerOf, layerOpen, layerStarts, previewLines, progressName, setTower, stageName } from "../src/tower.ts";

test("全塔序號換算成層與關", () => {
  setTower({ layers: 2, stages_per_layer: 100, boss_every: 10 });
  assert.equal(stageName(1), "第 1 層第 1 關");
  assert.equal(stageName(100), "第 1 層第 100 關");
  assert.equal(stageName(101), "第 2 層第 1 關");
  const starts = allStartStages();
  assert.equal(starts.length, 20);
  assert.deepEqual([starts[0], starts[1], starts[9], starts[10], starts[19]], [1, 11, 91, 101, 191]);
});

test("限時活動挑戰的目的地", () => {
  assert.equal(destination(-1), "限時活動挑戰");
  assert.equal(destination(1), "起始第 1 層第 1 關");
  assert.equal(progressName(-1), "限時活動挑戰");
  const boss = { floor: -1, boss: true, monsters: [{ name: "霜夜背誓者", count: 1, weaknesses: ["blunt" as const], drops: [] }] };
  assert.deepEqual(departLines([], -1, 0, boss), previewLines("挑戰目標", boss));
  assert.deepEqual(departLines([], -1, 0), ["限時活動目前沒有開放，請改選起始關。"]);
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

test("各層的起始關與是否開放", () => {
  setTower({ layers: 2, stages_per_layer: 100, boss_every: 10 });
  const starts = [1, 11, 21, 101];
  assert.deepEqual([layerOf(1), layerOf(100), layerOf(101)], [1, 1, 2]);
  assert.deepEqual(layerStarts(starts, 1), [1, 11, 21]);
  assert.deepEqual(layerStarts(starts, 2), [101]);
  assert.equal(layerOpen([1, 11], 2), false);
  assert.equal(layerOpen(starts, 2), true);
});
