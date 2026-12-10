import assert from "node:assert/strict";
import { test } from "node:test";
import { achievementRow, achievementRows, titled, unlockedSummary } from "../src/achievements.ts";
import type { Achievement } from "../src/protocol.ts";

const achievement = (id: string, unlocked: boolean): Achievement => ({
  id,
  name: id,
  description: "說明",
  title: "弒王者",
  unlocked,
  progress: unlocked ? 5 : 2,
  count: 5,
});

test("未解鎖顯示進度、沒有按鈕", () => {
  const row = achievementRow(achievement("a", false), "");
  assert.deepEqual(row.details, ["說明", "稱號：弒王者・進度 2/5"]);
  assert.equal(row.action, null);
});

test("已解鎖可掛上，使用中可取下", () => {
  assert.deepEqual(achievementRow(achievement("a", true), "").action, { label: "掛上稱號", value: "a" });
  const worn = achievementRow(achievement("a", true), "a");
  assert.equal(worn.title, "a（使用中）");
  assert.deepEqual(worn.action, { label: "取下稱號", value: "" });
});

test("已解鎖的排在前面", () => {
  const data = { achievements: [achievement("a", false), achievement("b", true), achievement("c", false)], selected: "" };
  assert.deepEqual(achievementRows(data).map((r) => r.key), ["b", "a", "c"]);
  assert.equal(unlockedSummary(data), "已解鎖 1/3");
});

test("稱號加在名稱前", () => {
  assert.equal(titled("艾琳", "弒王者"), "【弒王者】艾琳");
  assert.equal(titled("艾琳", ""), "艾琳");
  assert.equal(titled("艾琳", undefined), "艾琳");
});
