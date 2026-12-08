import assert from "node:assert/strict";
import { test } from "node:test";
import { eventLine } from "../src/character.ts";
import type { Quest } from "../src/protocol.ts";
import { currentGuide, guideOpenByDefault, guideSummary, questSections } from "../src/quests.ts";

function quest(id: string, category: Quest["category"], state: Quest["state"]): Quest {
  return {
    id,
    name: id,
    category,
    description: "說明",
    state,
    goal: { type: "kill", target: "灰脊狼", count: 10, progress: 3 },
    reward: { exp: 40, coins: 0, items: [{ item: { id: "wolf_fang", name: "灰狼獠牙" }, quantity: 2 }] },
  };
}

test("任務分成未完成與已完成，隱藏未解鎖的，可領獎的排最前", () => {
  const { pending, done } = questSections([quest("a", "guide", "done"), quest("b", "guide", "active"), quest("c", "hunt", "ready"), quest("d", "hunt", "locked")]);
  assert.deepEqual(pending.map((r) => r.key), ["c", "b"]);
  assert.deepEqual(done.map((r) => r.key), ["a"]);
  assert.equal(pending[1].detail, "擊倒灰脊狼 3/10・獎勵：經驗 40・灰狼獠牙 ×2");
});

test("新手引導指向第一個未完成的引導任務", () => {
  assert.equal(currentGuide([quest("a", "guide", "done"), quest("b", "guide", "ready")])?.key, "b");
  assert.equal(currentGuide([quest("a", "guide", "done"), quest("h", "hunt", "active")]), null);
});

test("新手引導摘要顯示目前任務與進度，可領獎時註明", () => {
  assert.equal(guideSummary([quest("a", "guide", "done"), quest("b", "guide", "active")]), "新手引導：b 3/10");
  assert.equal(guideSummary([quest("b", "guide", "ready")]), "新手引導：b 可領獎");
  assert.equal(guideSummary([quest("a", "guide", "done"), quest("h", "hunt", "active")]), "");
});

test("完成第一個引導任務前預設展開，之後預設收合", () => {
  const cases: [Quest[], boolean][] = [
    [[quest("a", "guide", "active"), quest("b", "guide", "locked")], true],
    [[quest("a", "guide", "ready")], true],
    [[quest("h", "hunt", "done"), quest("a", "guide", "active")], true],
    [[quest("a", "guide", "done"), quest("b", "guide", "active")], false],
  ];
  for (const [quests, open] of cases) assert.equal(guideOpenByDefault(quests), open);
});

test("關卡間事件列出寶箱收穫與 HP / SP 變化", () => {
  const base = { name: "寶箱", kind: "chest" as const, line: "角落有寶箱", coins: 0, items: [], hp: 0, sp: 0 };
  assert.equal(eventLine({ ...base, coins: 8, items: [{ name: "灰狼獠牙", quantity: 1 }] }), "角落有寶箱：晶幣 +8・灰狼獠牙 ×1");
  assert.equal(eventLine({ ...base, kind: "trap", line: "尖刺", hp: -10 }), "尖刺：HP -10");
  assert.equal(eventLine({ ...base, kind: "spring", line: "清泉" }), "清泉");
});
