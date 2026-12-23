import assert from "node:assert/strict";
import { test, type TestContext } from "node:test";
import type { ToPeer } from "../src/static/core.ts";
import type { Link, RendezvousHandlers } from "../src/static/link.ts";
import { JOIN_TIMEOUT_MS, joinFailure, LINGER_MS, Network } from "../src/static/network.ts";

function fakeLink() {
  const sent: string[] = [];
  const link: Link & { sent: string[]; closed: boolean } = {
    sent,
    closed: false,
    send: (text) => sent.push(text),
    close: () => (link.closed = true),
    onmessage: null,
    onclose: null,
  };
  return link;
}

function setup(t: TestContext) {
  t.mock.timers.enable({ apis: ["setTimeout"] });
  const posted: ToPeer[] = [];
  const rooms: { code: string; handlers: RendezvousHandlers; left: boolean }[] = [];
  const state = { searching: false, remembered: "" };
  const network = new Network({
    post: (m) => posted.push(m),
    openRelays: () => 1,
    searching: (active) => (state.searching = active),
    remember: (code) => (state.remembered = code),
    rendezvous: (code, handlers) => {
      const room = { code, handlers, left: false };
      rooms.push(room);
      return { leave: async () => void (room.left = true) };
    },
  });
  /** 讓已完成的 Promise 接續執行。 */
  const settle = async () => {
    for (let i = 0; i < 10; i++) await Promise.resolve();
  };
  const linger = async () => {
    await settle();
    t.mock.timers.tick(LINGER_MS);
    await settle();
  };
  return { network, state, posted, rooms, settle, linger, tick: (ms: number) => t.mock.timers.tick(ms) };
}

test("連線事件與訊息以編號對應", async (t) => {
  const { network, posted, rooms, settle } = setup(t);
  network.handle({ type: "peer.host", code: "ABC234" });
  await settle();
  const [a, b] = [fakeLink(), fakeLink()];
  rooms[0]!.handlers.link(a);
  rooms[0]!.handlers.link(b);
  network.handle({ type: "peer.send", link: 2, text: "乙" });
  a.onmessage?.("甲");
  b.onclose?.();
  network.handle({ type: "peer.send", link: 2, text: "已離線" });
  assert.deepEqual([a.sent, b.sent], [[], ["乙"]]);
  assert.deepEqual(posted, [
    { type: "peer.open", link: 1 },
    { type: "peer.open", link: 2 },
    { type: "peer.text", link: 1, text: "甲" },
    { type: "peer.closed", link: 2 },
  ]);
});

test("離開後稍等才關閉房間，期間不再回報事件，也不提早進入下一個房間", async (t) => {
  const { network, posted, rooms, settle, linger } = setup(t);
  network.handle({ type: "peer.host", code: "ABC234" });
  await settle();
  const link = fakeLink();
  rooms[0]!.handlers.link(link);
  posted.length = 0;
  network.handle({ type: "peer.send", link: 1, text: "再見" });
  network.handle({ type: "peer.leave" });
  network.handle({ type: "peer.join", code: "ABC234" });
  link.onmessage?.("太晚");
  link.onclose?.();
  rooms[0]!.handlers.link(fakeLink());
  await settle();
  assert.deepEqual([posted, link.sent, link.closed, rooms.length], [[], ["再見"], false, 1]);
  await linger();
  assert.deepEqual([link.closed, rooms[0]!.left, rooms.length], [true, true, 2]);
});

test("逾時回報原因；已加入或離開後不回報", async (t) => {
  const { network, state, posted, tick } = setup(t);
  network.handle({ type: "peer.join", code: "ABC234" });
  assert.equal(state.searching, true);
  network.handle({ type: "peer.joined" });
  assert.equal(state.searching, false);
  tick(JOIN_TIMEOUT_MS);
  network.handle({ type: "peer.join", code: "ABC234" });
  network.handle({ type: "peer.leave" });
  tick(JOIN_TIMEOUT_MS);
  assert.deepEqual(posted, []);
  network.handle({ type: "peer.join", code: "ABC234" });
  tick(JOIN_TIMEOUT_MS);
  assert.deepEqual(posted, [{ type: "peer.failed", message: joinFailure(1, false) }]);
});

test("失敗原因分成無法直連、中繼站不通與找不到隊長", () => {
  assert.match(joinFailure(3, true), /無法直接連線/);
  assert.match(joinFailure(0, false), /中繼站/);
  assert.match(joinFailure(3, false), /找不到隊長/);
});

test("手動連上的隊長直接使用，邀請碼不同時不用", async (t) => {
  const { network, posted, rooms, settle } = setup(t);
  const used = fakeLink();
  network.prepare("ABC234", used);
  network.handle({ type: "peer.join", code: "ABC234" });
  await settle();
  assert.deepEqual([posted, rooms.length], [[{ type: "peer.open", link: 1 }], 0]);

  const other = fakeLink();
  network.prepare("ABC234", other);
  network.handle({ type: "peer.join", code: "XYZ789" });
  await settle();
  assert.deepEqual([other.closed, rooms.length], [true, 1]);
});
