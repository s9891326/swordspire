// 圖示背包（UI-13）：圖示對應與提示框位置。
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { test } from "node:test";
import { itemIcon } from "../src/itemIcon.ts";
import { placeTip } from "../src/tooltip.ts";

test("每個素材與消耗品都有專屬圖示，其他道具用類別預設", () => {
  const dir = new URL("../../content/items/", import.meta.url);
  const yaml = readdirSync(dir).map((f) => readFileSync(new URL(f, dir), "utf8")).join("\n");
  const defaults = [itemIcon("unknown", "material"), itemIcon("unknown", "consumable")];
  assert.notDeepEqual(defaults[0], defaults[1]);
  assert.deepEqual(itemIcon("toString", "material"), defaults[0]);
  const entries = yaml.split(/^- /m).flatMap((block) => {
    const id = /\bid: (\w+)/.exec(block)?.[1];
    const kind = /\bkind: (material|consumable)\b/.exec(block)?.[1];
    return id && kind ? [{ id, kind: kind as "material" | "consumable" }] : [];
  });
  assert.ok(entries.length > 20);
  for (const { id, kind } of entries) assert.ok(!defaults.includes(itemIcon(id, kind)), `${id} 沒有專屬圖示`);
});

test("提示框不超出畫面", () => {
  const view = { width: 320, height: 600 };
  const tip = { width: 200, height: 100 };
  const anchor = (left: number, top: number) => ({ left, top, bottom: top + 70, width: 70 });
  assert.deepEqual(placeTip(anchor(125, 100), tip, view), { left: 60, top: 176 });
  assert.deepEqual(placeTip(anchor(0, 100), tip, view), { left: 6, top: 176 });
  assert.deepEqual(placeTip(anchor(250, 500), tip, view), { left: 114, top: 394 });
  assert.deepEqual(placeTip(anchor(125, 20), { width: 200, height: 560 }, view), { left: 60, top: 34 });
});
