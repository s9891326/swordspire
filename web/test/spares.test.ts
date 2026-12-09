import assert from "node:assert/strict";
import { test } from "node:test";
import { loadSpareSort, saveSpareSort } from "../src/preference.ts";
import type { Spare } from "../src/protocol.ts";
import { type SpareSort, sortSpares, spareDurability, spareSorts, spareTag } from "../src/spares.ts";

function spare(over: Partial<Spare>): Spare {
  return { equipment_id: 1, name: "鐵劍", slot: "main_hand", weapon: "單手劍", attack: 8, defense: 0, durability: 600, max_durability: 600, ...over };
}

const spares = [
  spare({ equipment_id: 5, name: "霜華", attack: 8, durability: 300 }),
  spare({ equipment_id: 2, name: "千鈞", attack: 11, durability: 600 }),
  spare({ equipment_id: 9, name: "霜華", attack: 8, durability: 600 }),
  spare({ equipment_id: 3, name: "圓盾", slot: "off_hand", weapon: "", attack: 0, defense: 6, durability: 0, max_durability: 0 }),
  spare({ equipment_id: 7, name: "破曉", attack: 12, durability: 450 }),
];

test("各排序方式的順序，同值依名稱再依裝備編號", () => {
  const cases: { sort: SpareSort; want: number[] }[] = [
    { sort: "attack", want: [7, 2, 5, 9, 3] },
    { sort: "defense", want: [3, 2, 7, 5, 9] },
    { sort: "durability", want: [2, 9, 7, 5, 3] },
    { sort: "name", want: [...spares].sort((a, b) => a.name.localeCompare(b.name, "zh-Hant") || a.equipment_id - b.equipment_id).map((s) => s.equipment_id) },
    { sort: "acquired", want: [2, 3, 5, 7, 9] },
  ];
  for (const { sort, want } of cases) {
    assert.deepEqual(sortSpares(spares, sort).map((s) => s.equipment_id), want, sort);
  }
  // 同名同攻擊時依裝備編號。
  assert.deepEqual(sortSpares(spares, "name").filter((s) => s.name === "霜華").map((s) => s.equipment_id), [5, 9]);
});

test("排序不改動原陣列", () => {
  const before = spares.map((s) => s.equipment_id);
  sortSpares(spares, "attack");
  assert.deepEqual(spares.map((s) => s.equipment_id), before);
});

test("每列的標籤與耐久", () => {
  assert.equal(spareTag(spares[0]), "主手・單手劍");
  assert.equal(spareTag(spares[3]), "副手");
  assert.equal(spareDurability(spares[0]), "300／600");
  assert.equal(spareDurability(spares[3]), "—");
});

test("排序偏好預設攻擊高到低並記住選擇", () => {
  assert.equal(spareSorts[0].value, "attack");
  const data = new Map<string, string>();
  const store = () => ({ getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) });
  assert.equal(loadSpareSort(store), "attack");
  saveSpareSort(store, "durability");
  assert.equal(loadSpareSort(store), "durability");
  data.set("swordspire.spare-sort", "bogus");
  assert.equal(loadSpareSort(store), "attack");
  const broken = () => {
    throw new Error("blocked");
  };
  assert.equal(loadSpareSort(broken), "attack");
  saveSpareSort(broken, "name");
});
