import assert from "node:assert/strict";
import { test } from "node:test";
import { canDepart, isLeader, memberText, hostGone, reasonText, summaryText, titleText } from "../src/party.ts";
import type { Party } from "../src/protocol.ts";

function party(you: string, offline: boolean[]): Party {
  return {
    code: "ABC234",
    name: "三樓練功隊",
    description: "新手歡迎",
    public: false,
    floor: 1,
    floors: [1],
    you,
    in_battle: false,
    members: offline.map((off, i) => ({
      id: `p${i + 1}`,
      name: `角色${i + 1}`,
      level: 1,
      weapon: "劍",
      mode: "attack" as const,
      leader: i === 0,
      offline: off,
    })),
  };
}

test("隊長不用準備就能出發，但成員離線、戰鬥中或沒人自動戰鬥時不行", () => {
  assert.equal(isLeader(party("p1", [false, false])), true);
  assert.equal(canDepart(party("p1", [false, false])), true);
  assert.equal(canDepart(party("p1", [false, true])), false);
  assert.equal(canDepart(party("p2", [false, false])), false);
  const town = party("p1", [false, false]);
  assert.equal(canDepart({ ...town, in_battle: true }), false);
  assert.equal(canDepart({ ...town, members: town.members.map((m) => ({ ...m, mode: "defend" })) }), false);
});

test("隊伍文字", () => {
  const [leader, other] = party("p1", [false, true]).members;
  assert.equal(titleText(party("p1", [false])), "邀請碼 ABC234・私人隊伍");
  assert.equal(memberText(leader!), "角色1・等級 1・劍（隊長、自動戰鬥）");
  assert.equal(memberText(other!), "角色2・等級 1・劍（自動戰鬥、離線）");
  assert.equal(titleText({ ...party("p1", [false]), in_battle: true }), "邀請碼 ABC234・私人隊伍・戰鬥中");
  assert.equal(
    summaryText({ code: "ABC234", name: "三樓練功隊", description: "新手歡迎", floor: 6, leader: "甲", members: 2, max: 6 }),
    "隊長 甲・起始第 1 層第 6 關・2/6 人",
  );
});

test("提示非自願離開隊伍的原因", () => {
  assert.match(reasonText({ party: null, reason: "disbanded" }), /解散/);
  assert.match(reasonText({ party: null, reason: "lost" }), /中斷/);
  assert.equal(reasonText({ party: null, reason: "kicked" }), "你已被移出隊伍。");
  assert.equal(reasonText({ party: party("p1", [false]), reason: "departed" }), "");
  assert.equal(reasonText({ party: null, reason: "left" }), "");
  assert.equal(reasonText({ party: null }), "");
});

test("隊長離開或斷線時，進行中的爬塔也結束", () => {
  assert.equal(hostGone({ party: null, reason: "lost" }), true);
  assert.equal(hostGone({ party: null, reason: "disbanded" }), true);
  assert.equal(hostGone({ party: null, reason: "kicked" }), false);
});
