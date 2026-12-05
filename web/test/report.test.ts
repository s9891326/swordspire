import assert from "node:assert/strict";
import { test } from "node:test";
import { loadFilter, saveFilter } from "../src/preference.ts";
import type { Line, LineTag } from "../src/protocol.ts";
import { isDivider, isKey, lineClass, segments } from "../src/report.ts";

function line(over: Partial<Line> = {}): Line {
  return { seq: 1, tick: 0, category: "ally", text: "阿凱 → 灰脊狼｜31｜HP 31/180", ...over };
}

test("重點只列指定的標記", () => {
  const key: LineTag[] = ["telegraph", "parry", "dodge", "interrupt", "broken", "switch", "critical", "defeated", "revived", "phase", "enrage", "clear", "wipe"];
  for (const tag of key) assert.equal(isKey(line({ tags: [tag] })), true, tag);
  assert.equal(isKey(line()), false);
  assert.equal(isKey(line({ tags: ["stage"] })), false);
  // 只看標記，不比對文字。
  assert.equal(isKey(line({ text: "招架成功 破綻 暴擊" })), false);
});

test("樣式類別區分分隔標題與重點", () => {
  assert.equal(lineClass(line()), "line ally");
  assert.equal(lineClass(line({ tags: ["parry"] })), "line ally tag-parry key");
  const stage = line({ category: "system", tags: ["stage"] });
  assert.equal(isDivider(stage), true);
  assert.equal(lineClass(stage), "line system tag-stage divider");
});

test("依伺服器給的位置切出傷害數字", () => {
  const text = line().text;
  const at = text.indexOf("31");
  assert.deepEqual(segments(line({ damage_at: at, damage_len: 2 })), [
    { text: text.slice(0, at), damage: false },
    { text: "31", damage: true },
    { text: "｜HP 31/180", damage: false },
  ]);
  // 起點為 0 時伺服器省略 damage_at。
  assert.deepEqual(segments(line({ text: "31 點", damage_len: 2 })), [
    { text: "31", damage: true },
    { text: " 點", damage: false },
  ]);
  assert.deepEqual(segments(line()), [{ text, damage: false }]);
  assert.deepEqual(segments(line({ damage_at: 999, damage_len: 2 })), [{ text, damage: false }]);
});

test("戰報篩選預設全部並記住選擇", () => {
  const data = new Map<string, string>();
  const store = () => ({ getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) });
  assert.equal(loadFilter(store), "all");
  saveFilter(store, "key");
  assert.equal(loadFilter(store), "key");
  const broken = () => {
    throw new Error("blocked");
  };
  assert.equal(loadFilter(broken), "all");
  saveFilter(broken, "key");
});
