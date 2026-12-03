import assert from "node:assert/strict";
import { test } from "node:test";
import { CLOSE_GOING_AWAY, CLOSE_LOGGED_OUT, CLOSE_REPLACED, disconnect } from "../src/auth.ts";

test("登出的中斷回到登入畫面", () => {
  assert.deepEqual(disconnect(CLOSE_LOGGED_OUT, true), { login: true });
});

test("被新連線取代時說明原因", () => {
  assert.deepEqual(disconnect(CLOSE_REPLACED, false), { login: false, notice: "這個帳號已在其他地方連線。" });
});

test("其他中斷在戰鬥中會提示可重新連線", () => {
  assert.deepEqual(disconnect(1006, true), { login: false, notice: "與伺服器的連線中斷，限時內重新連線可回到戰鬥。" });
});

test("伺服器關閉時說明爬塔已中止", () => {
  assert.deepEqual(disconnect(CLOSE_GOING_AWAY, false), {
    login: false,
    notice: "伺服器關閉，爬塔已中止，先前通過關卡的收穫已帶回。請稍後重新整理。",
  });
});
