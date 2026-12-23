import assert from "node:assert/strict";
import { test } from "node:test";
import { decodeSignal, encodeSignal, inbox, joiner, split } from "../src/static/manual.ts";

test("連線碼可以還原，容許聊天軟體換行", async () => {
  const signal = { code: "ABC234", kind: "offer" as const, sdp: "v=0\r\n".repeat(200) };
  const text = await encodeSignal(signal);
  assert.match(text, /^SS1\.[\w-]+$/);
  assert.ok(text.length < 200, `壓縮後 ${text.length} 字`);
  assert.deepEqual(await decodeSignal(` ${text.slice(0, 20)}\n${text.slice(20)} `, "offer"), signal);
});

test("連線碼不完整或貼錯欄位時說明原因", async () => {
  const text = await encodeSignal({ code: "ABC234", kind: "answer", sdp: "v=0" });
  await assert.rejects(decodeSignal(text.slice(0, -6), "answer"), /不完整/);
  await assert.rejects(decodeSignal("ABC234", "answer"), /不完整/);
  await assert.rejects(decodeSignal(text, "offer"), /這是回覆碼/);
});

test("長訊息分段後可以接回", () => {
  const join = joiner();
  for (const text of ["", "短", "劍".repeat(16_000), "劍".repeat(40_001)]) {
    const parts = split(text);
    assert.ok(parts.every((p) => p.length <= 16_001));
    assert.deepEqual(parts.map(join).filter((p) => p !== null), [text]);
  }
});

test("開始接收前的訊息依序保留", () => {
  const box = inbox();
  const got: string[] = [];
  box.put("一");
  box.put("二");
  box.receiver = (text) => got.push(text);
  box.put("三");
  assert.deepEqual(got, ["一", "二", "三"]);
});
