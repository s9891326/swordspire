import assert from "node:assert/strict";
import { test } from "node:test";
import { endedDate, firstClearDetail, memberText, outcomeText, partySize, rankCells, rankDetail } from "../src/leaderboard.ts";
import type { RankEntry } from "../src/protocol.ts";

const entry: RankEntry = {
  rank: 1,
  name: "艾琳",
  level: 25,
  self: true,
  floor: 112,
  start_floor: 101,
  end_floor: 113,
  wiped: true,
  ended_at: "2026-12-01T12:00:00Z",
  members: [
    { name: "艾琳", weapon: "赤紋細劍", weapon_kind: "細劍" },
    { name: "布蘭", weapon: "拳頭" },
  ],
};

test("排行列顯示名次、名稱、等級、最高關與隊伍人數", () => {
  assert.deepEqual(rankCells(entry), ["1", "艾琳", "等級 25", "第 2 層第 12 關", "2 人隊伍"]);
  assert.equal(partySize(1), "單人");
});

test("明細列出結束方式、日期與每位隊員的武器", () => {
  assert.deepEqual(rankDetail(entry), {
    title: "最高通過第 2 層第 12 關",
    lines: ["從第 2 層第 1 關出發，在第 2 層第 13 關全滅（2026/12/01）", "艾琳・赤紋細劍（細劍）", "布蘭・拳頭"],
  });
  assert.equal(outcomeText({ ...entry, wiped: false }), "平安回城");
});

test("武器名稱與種類相同時不重複", () => {
  assert.equal(memberText({ name: "小雪", weapon: "細劍", weapon_kind: "細劍" }), "小雪・細劍");
});

test("無法解析的時間不顯示日期", () => {
  assert.equal(endedDate("not a date"), "");
  assert.equal(rankDetail({ ...entry, ended_at: "" }).lines[0], "從第 2 層第 1 關出發，在第 2 層第 13 關全滅");
});

test("首殺紀錄列出日期、人數與帶稱號的隊員", () => {
  const detail = firstClearDetail({
    floor: 10,
    cleared_at: "not a date",
    self: true,
    members: [{ name: "艾琳", title: "弒王者", weapon: "拳頭" }],
  });
  assert.ok(detail.title.endsWith("（你的隊伍）"));
  assert.deepEqual(detail.lines, ["單人", "【弒王者】艾琳・拳頭"]);
});
