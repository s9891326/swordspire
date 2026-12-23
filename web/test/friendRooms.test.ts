import assert from "node:assert/strict";
import { test } from "node:test";
import type { ToFriends } from "../src/static/core.ts";
import { friendLink, sharedCode } from "../src/static/friendCode.ts";
import { FriendRooms } from "../src/static/friendRooms.ts";
import type { Link, RendezvousHandlers } from "../src/static/link.ts";

function setup() {
  const posted: ToFriends[] = [];
  const log: string[] = [];
  const handlers = new Map<string, RendezvousHandlers>();
  const rooms = new FriendRooms({
    post: (m) => posted.push(m),
    rendezvous: (code, h) => {
      log.push(`進入 ${code}`);
      handlers.set(code, h);
      return { leave: async () => void log.push(`離開 ${code}`) };
    },
  });
  const settle = async () => {
    for (let i = 0; i < 20; i++) await Promise.resolve();
  };
  return { rooms, posted, log, handlers, settle };
}

function fakeLink(sent: string[] = []): Link {
  return { send: (text) => sent.push(text), close: () => sent.push("關閉"), onmessage: null, onclose: null };
}

test("只進出有變動的房間", async () => {
  const { rooms, log, settle } = setup();
  rooms.handle({ type: "friend.rooms", rooms: ["甲", "乙"] });
  await settle();
  rooms.handle({ type: "friend.rooms", rooms: ["乙", "丙"] });
  await settle();
  assert.deepEqual(log, ["進入 甲", "進入 乙", "離開 甲", "進入 丙"]);
  rooms.handle({ type: "friend.rooms", rooms: ["甲", "乙", "丙"] });
  await settle();
  assert.deepEqual(log.slice(4), ["進入 甲"]);
});

test("排隊期間移除又加回時不重複進出", async () => {
  const { rooms, log, settle } = setup();
  for (const list of [["甲"], [], ["甲"]]) rooms.handle({ type: "friend.rooms", rooms: list });
  await settle();
  assert.deepEqual(log, ["進入 甲"]);
});

test("連線事件帶房間名稱，離開後的連線直接關閉", async () => {
  const { rooms, posted, handlers, settle } = setup();
  rooms.handle({ type: "friend.rooms", rooms: ["甲"] });
  await settle();
  const sent: string[] = [];
  const link = fakeLink(sent);
  handlers.get("甲")?.link(link);
  link.onmessage?.("你好");
  rooms.handle({ type: "friend.send", link: 1, text: "嗨" });
  link.onclose?.();
  assert.deepEqual(posted, [
    { type: "friend.open", link: 1, room: "甲" },
    { type: "friend.text", link: 1, text: "你好" },
    { type: "friend.closed", link: 1 },
  ]);
  assert.deepEqual(sent, ["嗨"]);

  rooms.handle({ type: "friend.rooms", rooms: [] });
  const late: string[] = [];
  handlers.get("甲")?.link(fakeLink(late));
  assert.deepEqual(late, ["關閉"]);
  assert.equal(posted.length, 3);
});

test("中繼站狀態改變時才回報", () => {
  const { rooms, posted } = setup();
  for (const open of [0, 0, 2, 3, 0]) rooms.relays(open);
  assert.deepEqual(posted.map((m) => m.type === "friend.relays" && m.online), [false, true, false]);
});

test("分享連結可還原好友碼，不正確的內容忽略", () => {
  const code = "A".repeat(48) + "2345";
  const link = friendLink("https://example.test/game/?x=1#old", code);
  assert.equal(link, `https://example.test/game/#friend=${code}`);
  assert.equal(sharedCode(new URL(link).hash), code);
  assert.equal(sharedCode("#friend=abc"), "");
  assert.equal(sharedCode("#other"), "");
});
