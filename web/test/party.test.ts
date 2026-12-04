import assert from "node:assert/strict";
import { test } from "node:test";
import { canDepart, isLeader, memberText, reasonText, summaryText, titleText } from "../src/party.ts";
import type { Party } from "../src/protocol.ts";

function party(you: string, ready: boolean[]): Party {
  return {
    code: "ABC234",
    public: false,
    floor: 1,
    floors: [1],
    you,
    in_battle: false,
    members: ready.map((r, i) => ({
      id: `p${i + 1}`,
      name: `角色${i + 1}`,
      level: 1,
      weapon: "劍",
      mode: "attack" as const,
      ready: r,
      leader: i === 0,
      offline: false,
    })),
  };
}

test("只有隊長能在全員準備後出發", () => {
  assert.equal(isLeader(party("p1", [true, true])), true);
  assert.equal(canDepart(party("p1", [true, true])), true);
  assert.equal(canDepart(party("p1", [false, true])), false);
  assert.equal(canDepart(party("p1", [true, false])), false);
  assert.equal(canDepart(party("p2", [true, true])), false);
  const ready = party("p1", [true, true]);
  assert.equal(canDepart({ ...ready, in_battle: true }), false);
  assert.equal(canDepart({ ...ready, members: ready.members.map((m) => ({ ...m, mode: "defend" })) }), false);
});

test("隊伍文字", () => {
  const [leader, other] = party("p1", [true, false]).members;
  assert.equal(titleText(party("p1", [true])), "邀請碼 ABC234・私人隊伍");
  assert.equal(memberText(leader!), "角色1・等級 1・劍（隊長、自動戰鬥、已準備）");
  assert.equal(memberText(other!), "角色2・等級 1・劍（自動戰鬥、未準備）");
  assert.equal(titleText({ ...party("p1", [true]), in_battle: true }), "邀請碼 ABC234・私人隊伍・戰鬥中");
  assert.equal(
    summaryText({ code: "ABC234", floor: 6, leader: "甲", members: 2, max: 6 }),
    "甲 的隊伍・起始第 1 層第 6 關・2/6 人",
  );
});

test("只提示被移出", () => {
  assert.equal(reasonText({ party: null, reason: "kicked" }), "你已被移出隊伍。");
  assert.equal(reasonText({ party: party("p1", [false]), reason: "departed" }), "");
  assert.equal(reasonText({ party: null, reason: "left" }), "");
  assert.equal(reasonText({ party: null }), "");
});
