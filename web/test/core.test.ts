import assert from "node:assert/strict";
import { test } from "node:test";
import { FatalError } from "../src/transport.ts";
import { Core, type FromCore, type ToCore } from "../src/static/core.ts";

function setup() {
  const sent: ToCore[] = [];
  let deliver: (message: FromCore) => void = () => {};
  const core = new Core({ post: (m) => sent.push(m), listen: (handler) => (deliver = handler) });
  return { core, sent, deliver: (m: FromCore) => deliver(m) };
}

const tick = () => new Promise((resolve) => setTimeout(resolve));

test("請求等核心就緒後才送出，並依編號對應回應", async () => {
  const { core, sent, deliver } = setup();
  const first = core.request("/api/character");
  const second = core.request("/api/shop/buy", { method: "POST", body: '{"item":"x"}' });
  await tick();
  assert.equal(sent.length, 0);
  deliver({ type: "ready", version: "v1" });
  assert.equal(await core.ready, "v1");
  await tick();
  assert.deepEqual(sent, [
    { type: "request", id: 1, method: "GET", path: "/api/character", body: "" },
    { type: "request", id: 2, method: "POST", path: "/api/shop/buy", body: '{"item":"x"}' },
  ]);
  deliver({ type: "response", id: 2, status: 409, body: '{"message":"晶幣不足"}' });
  deliver({ type: "response", id: 1, status: 204, body: "" });
  assert.deepEqual([(await second).status, await (await second).json()], [409, { message: "晶幣不足" }]);
  assert.equal((await first).status, 204);
});

test("核心無法啟動時請求失敗", async () => {
  const { core, deliver } = setup();
  const pending = core.request("/api/character");
  deliver({ type: "failed", message: "不能保存進度" });
  await assert.rejects(pending, new FatalError("不能保存進度"));
});

test("即時連線：開啟、收發與中斷", () => {
  const { core, sent, deliver } = setup();
  const events: string[] = [];
  const socket = core.connect({
    open: () => events.push("open"),
    message: (text) => events.push(text),
    close: (code) => events.push(`close ${code}`),
  });
  assert.equal(socket.open, false);
  deliver({ type: "socket.open", socket: 1 });
  assert.equal(socket.open, true);
  socket.send("hi");
  deliver({ type: "socket.message", socket: 1, text: "hello" });
  deliver({ type: "socket.close", socket: 1, code: 4001, reason: "" });
  assert.equal(socket.open, false);
  deliver({ type: "socket.message", socket: 1, text: "太晚" });
  assert.deepEqual(events, ["open", "hello", "close 4001"]);
  assert.deepEqual(sent, [{ type: "socket.open", socket: 1 }, { type: "socket.send", socket: 1, text: "hi" }]);
});

test("主動關閉後不再收到事件", () => {
  const { core, sent, deliver } = setup();
  const events: string[] = [];
  const socket = core.connect({ open: () => events.push("open"), message: () => {}, close: () => events.push("close") });
  deliver({ type: "socket.open", socket: 1 });
  socket.close();
  deliver({ type: "socket.close", socket: 1, code: 1001, reason: "" });
  assert.equal(socket.open, false);
  assert.deepEqual(events, ["open"]);
  assert.deepEqual(sent.at(-1), { type: "socket.close", socket: 1 });
});

test("匯出與匯入存檔", async () => {
  const { core, sent, deliver } = setup();
  deliver({ type: "ready", version: "v1" });
  const exported = core.exportSave();
  const imported = core.importSave("{}");
  await tick();
  assert.deepEqual(sent, [{ type: "export", id: 1 }, { type: "import", id: 2, save: "{}" }]);
  deliver({ type: "imported", id: 2, error: "存檔的格式不正確" });
  deliver({ type: "exported", id: 1, save: "存檔" });
  assert.deepEqual([await exported, await imported], ["存檔", "存檔的格式不正確"]);
});
