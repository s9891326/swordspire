import assert from "node:assert/strict";
import { test } from "node:test";
import { addInvitation, friendKey, friendText, invitedText, inviteBlock } from "../src/friends.ts";
import type { Friend, Party } from "../src/protocol.ts";

const friend: Friend = { name: "小雪", level: 3, weapon: "細劍", status: "town" };

function party(members: number, inBattle = false): Party {
  const member = { id: "p1", name: "我", level: 1, weapon: "劍", mode: "attack" as const, leader: true, offline: false };
  return { code: "AAAAAA", name: "我的隊伍", description: "", public: false, floor: 1, floors: [1], you: "p1", in_battle: inBattle, members: Array.from({ length: members }, () => member) };
}

test("好友列顯示狀態，邀請中的對象沒有狀態", () => {
  assert.equal(friendText(friend), "小雪・等級 3・細劍（在城鎮）");
  assert.equal(friendText({ name: "小雪", level: 3, weapon: "細劍" }), "小雪・等級 3・細劍");
});

test("隊伍可加入或沒有隊伍，且好友在城鎮時能邀請", () => {
  assert.equal(inviteBlock(friend, party(5), true), "");
  assert.notEqual(inviteBlock(friend, party(1), false), "");
  assert.equal(inviteBlock(friend, null, true), "");
  assert.equal(inviteBlock({ ...friend, status: "run" }, null, true), "好友不在城鎮");
  assert.equal(inviteBlock(friend, party(1, true), true), "隊伍戰鬥中");
  assert.equal(inviteBlock(friend, party(6), true), "隊伍已滿");
  for (const status of ["offline", "party", "run"] as const) {
    assert.equal(inviteBlock({ ...friend, status }, party(1), true), "好友不在城鎮");
  }
});

test("邀請提示說明是否建立了隊伍", () => {
  assert.equal(invitedText("小雪"), "已邀請 小雪。");
  assert.equal(invitedText("小雪", true), "已建立私人隊伍並邀請 小雪。");
});

test("同一位好友的新邀請取代舊的", () => {
  const first = addInvitation([], { name: "甲", code: "AAAAAA", floor: 1 });
  const both = addInvitation(first, { name: "乙", code: "BBBBBB", floor: 1 });
  assert.deepEqual(addInvitation(both, { name: "甲", code: "CCCCCC", floor: 1 }).map((i) => i.code), ["BBBBBB", "CCCCCC"]);
});

test("有好友碼時以末 4 碼區分同名的好友，並用好友碼指定對象", () => {
  const coded: Friend = { ...friend, code: "AAAABBBBWXYZ", status: "unknown" };
  assert.equal(friendText(coded), "小雪（WXYZ）・等級 3・細劍（狀態不明）");
  assert.equal(friendKey(coded), "AAAABBBBWXYZ");
  assert.equal(friendKey(friend), "小雪");
  assert.match(friendText({ name: "", level: 0, weapon: "", code: "AAAABBBBWXYZ" }), /WXYZ.*等待對方/);
  assert.equal(inviteBlock(coded, null, true), "目前無法得知好友的狀態");
});
