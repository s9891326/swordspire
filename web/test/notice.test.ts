import assert from "node:assert/strict";
import { test } from "node:test";
import { announcement, createNotifier, type Notice, SUCCESS_MS } from "../src/notice.ts";

function setup() {
  const shown: Notice[] = [];
  const timers = new Map<number, { run: () => void; ms: number }>();
  let next = 0;
  const notify = createNotifier((n) => shown.push(n), {
    set: (run, ms) => {
      timers.set(++next, { run, ms });
      return next;
    },
    clear: (id) => void timers.delete(id),
  });
  return { notify, shown, timers };
}

test("成功訊息 4 秒後自動消失", () => {
  const { notify, shown, timers } = setup();
  notify("已購買。", "success");
  const [timer] = timers.values();
  assert.equal(timer?.ms, SUCCESS_MS);
  assert.equal(SUCCESS_MS, 4000);
  timer?.run();
  assert.equal(shown.at(-1)?.text, "");
});

test("失敗訊息不自動消失，且取消前一則成功訊息的計時", () => {
  const { notify, shown, timers } = setup();
  notify("已購買。", "success");
  notify("晶幣不足");
  assert.equal(timers.size, 0);
  assert.deepEqual(shown.at(-1), { text: "晶幣不足", kind: "error", canRetry: false });
});

test("成功訊息由 status 朗讀、失敗訊息由 alert 朗讀", () => {
  const base = { canRetry: false };
  assert.deepEqual(announcement({ ...base, text: "購買完成。", kind: "success" }), { status: "成功：購買完成。", alert: "" });
  assert.deepEqual(announcement({ ...base, text: "晶幣不足", kind: "error" }), { status: "", alert: "注意：晶幣不足" });
  assert.deepEqual(announcement({ ...base, text: "", kind: "error" }), { status: "", alert: "" });
});
