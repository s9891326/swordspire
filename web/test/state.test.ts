import assert from "node:assert/strict";
import { test } from "node:test";
import { loadRefill, loadStyle, saveRefill, saveStyle } from "../src/preference.ts";
import type { Fighter, Line, Snapshot } from "../src/protocol.ts";
import { applyMessage, canRetreat, cardFighters, continueDelayMs, partText, percent, resultText, secondsLeft, statusText, telegraphs } from "../src/state.ts";

const hero: Fighter = {
  id: "p1", name: "冒險者", team: "players",
  hp: 200, max_hp: 200, sp: 100, max_sp: 100, phase: "ready", mode: "attack",
};
const wolf: Fighter = {
  id: "m1", name: "灰脊狼", team: "monsters",
  hp: 180, max_hp: 180, sp: 0, max_sp: 0, phase: "windup",
  action: { name: "撲咬", telegraph: "灰脊狼後腿蓄力", target_id: "p1", impact_tick: 30 },
};
const line = (seq: number, text: string): Line => ({ seq, tick: seq, category: "ally", text });
const snapshot: Snapshot = {
  style: "mixed", styles: [], phase: "fight", floor: 1, tick: 5, ended: false, victory: false,
  fighters: [hero, wolf], lines: [line(1, "甲")],
};

test("快照取代戰鬥，事件接在後面", () => {
  const first = applyMessage(null, { type: "battle.snapshot", data: snapshot });
  const next = applyMessage(first, {
    type: "battle.events",
    data: { phase: "over", floor: 1, tick: 6, ended: true, victory: true, fighters: [hero], lines: [line(2, "乙")] },
  });
  assert.equal(next?.style, "mixed");
  assert.equal(next?.tick, 6);
  assert.equal(next?.victory, true);
  assert.deepEqual(next?.lines.map((l) => l.text), ["甲", "乙"]);

  const restyled = applyMessage(next, {
    type: "battle.snapshot",
    data: { ...snapshot, style: "brief", lines: [line(1, "丙")] },
  });
  assert.deepEqual(restyled?.lines.map((l) => l.text), ["丙"]);
});

test("沒有戰鬥時忽略事件，錯誤不改變戰鬥", () => {
  assert.equal(applyMessage(null, { type: "battle.events", data: snapshot }), null);
  const battle = applyMessage(null, { type: "battle.snapshot", data: snapshot });
  assert.equal(applyMessage(battle, { type: "error", data: { code: "x", message: "y" } }), battle);
});

test("只列出敵方的預兆，依判定時間排序", () => {
  const area: Fighter = { ...wolf, id: "m2", action: { name: "咆哮", telegraph: "吸氣", impact_tick: 10 } };
  const silent: Fighter = { ...wolf, id: "m3", action: { name: "普通攻擊", impact_tick: 8 } };
  const ally: Fighter = { ...hero, action: { name: "斬", telegraph: "舉劍", impact_tick: 1 } };
  const got = telegraphs({ ...snapshot, fighters: [ally, wolf, area, silent] });
  assert.deepEqual(got.map((t) => [t.actorId, t.target]), [["m2", "所有人"], ["m1", "冒險者"]]);
  assert.deepEqual(telegraphs({ ...snapshot, ended: true }), []);
});

test("倒數依本地時間推算且不為負", () => {
  const anchor = { tick: 10, at: 1000 };
  const cases: [impact: number, now: number, want: number][] = [
    [30, 1000, 2],
    [30, 1500, 1.5],
    [30, 3000, 0],
    [30, 9000, 0],
    [10, 1000, 0],
  ];
  for (const [impact, now, want] of cases) {
    assert.equal(secondsLeft(impact, anchor, now, 100), want, `impact ${impact} now ${now}`);
  }
});

test("狀態文字與血條比例", () => {
  assert.equal(statusText(hero), "待機");
  assert.equal(statusText(wolf), "蓄勢・撲咬");
  assert.equal(statusText({ ...hero, statuses: ["中毒", "出血"] }), "待機｜中毒、出血");
  assert.equal(percent(50, 200), 25);
  assert.equal(percent(-1, 200), 0);
  assert.equal(percent(1, 0), 0);
});

test("風格偏好存取，儲存空間無法使用時用預設值", () => {
  const data = new Map<string, string>();
  const store = () => ({
    getItem: (k: string) => data.get(k) ?? null,
    setItem: (k: string, v: string) => void data.set(k, v),
  });
  assert.equal(loadStyle(store, "mixed"), "mixed");
  saveStyle(store, "brief");
  assert.equal(loadStyle(store, "mixed"), "brief");

  const broken = () => {
    throw new Error("blocked");
  };
  assert.equal(loadStyle(broken, "mixed"), "mixed");
  saveStyle(broken, "brief");
});

const rest = { cleared: 1, next: 2, continue_at: 25, haul: { coins: 12, items: [] }, potions: 2 };

test("整備點訊息接在快照或事件之後，繼續戰鬥時清除", () => {
  const first = applyMessage(null, { type: "battle.snapshot", data: { ...snapshot, phase: "rest" } });
  assert.equal(first?.rest, null);
  const resting = applyMessage(first, { type: "run.intermission", data: rest });
  assert.deepEqual(resting?.rest, rest);
  assert.equal(telegraphs(resting!).length, 0, "整備點沒有預兆");
  assert.equal(applyMessage(null, { type: "run.intermission", data: rest }), null);

  const next = applyMessage(resting, {
    type: "battle.events",
    data: { phase: "fight", floor: 2, tick: 30, ended: false, victory: false, fighters: [hero], lines: [] },
  });
  assert.equal(next?.rest, null);
  assert.equal(next?.floor, 2);
  assert.equal(next?.phase, "fight");
});

test("自動補給偏好存取，不在可選值中或儲存空間無法使用時關閉", () => {
  const data = new Map<string, string>();
  const store = () => ({ getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) });
  assert.equal(loadRefill(store, [50, 70]), 0);
  saveRefill(store, 70);
  assert.equal(loadRefill(store, [50, 70]), 70);
  assert.equal(loadRefill(store, [50]), 0);
  assert.equal(loadRefill(() => { throw new Error("封鎖"); }, [50]), 0);
});

test("整備點中的更新保留整備點內容", () => {
  const first = applyMessage(null, { type: "battle.snapshot", data: { ...snapshot, phase: "rest" } });
  const resting = applyMessage(first, { type: "run.intermission", data: rest });
  const drunk = applyMessage(resting, { type: "battle.events", data: { ...snapshot, phase: "rest", lines: [] } });
  assert.deepEqual(drunk?.rest, rest);
});

test("繼續鈕在停留時間過後才能按", () => {
  const anchor = { tick: 15, at: 1000 };
  assert.equal(continueDelayMs(rest, anchor, 1000, 100), 1000);
  assert.equal(continueDelayMs(rest, anchor, 1400, 100), 600);
  assert.equal(continueDelayMs(rest, anchor, 2000, 100), 0);
  assert.equal(continueDelayMs(rest, anchor, 9000, 100), 0);
});

test("部位列文字：未破壞顯示耐久，破壞後標示已破壞", () => {
  assert.equal(partText({ id: "claw", name: "左前爪", hp: 800, max_hp: 1800, broken: false }), "左前爪：800/1,800");
  assert.equal(partText({ id: "claw", name: "左前爪", hp: 0, max_hp: 1800, broken: true }), "左前爪：已破壞");
});

test("卡片顯示：戰鬥中照實顯示，打完後只保留倒地，整趟結束的我方回滿", () => {
  const spent: Fighter = { ...hero, hp: 40, sp: 55, phase: "recovery", statuses: ["中毒"] };
  const fallen: Fighter = { ...hero, id: "p2", hp: 0, phase: "defeated" };
  const dead: Fighter = { ...wolf, hp: 0, phase: "defeated", action: undefined };
  const base = { ...snapshot, rest: null, fighters: [spent, fallen, dead] };

  assert.equal(cardFighters(base), base.fighters);

  const rest = cardFighters({ ...base, phase: "rest", fighters: [spent, { ...fallen, hp: 60 }, dead] });
  assert.deepEqual(rest.map((f) => [f.hp, f.sp, statusText(f)]), [[40, 55, ""], [60, 100, ""], [0, 0, "倒地"]]);

  const over = cardFighters({ ...base, phase: "over", ended: true });
  assert.deepEqual(over.map((f) => [f.hp, f.sp, statusText(f)]), [[200, 100, ""], [200, 100, "倒地"], [0, 0, "倒地"]]);
});

test("結果標題：回城、全滅、活動討伐與三種撤退", () => {
  const over = { ended: true, victory: true, floor: 3 };
  assert.equal(resultText({ ...over, ended: false }, -1), "");
  assert.equal(resultText(over, -1), "平安回城！HP / SP 已回滿");
  assert.equal(resultText({ ...over, floor: -1 }, -1), "討伐成功！HP / SP 已回滿");
  assert.equal(resultText({ ...over, victory: false }, -1), "全滅……回城後 HP / SP 回滿");
  assert.match(resultText({ ...over, retreat: "order" }, -1), /^撤退回城……本趟晶幣失去一半/);
  assert.match(resultText({ ...over, retreat: "timeout" }, -1), /^關卡超過時限，全隊撤退/);
  assert.match(resultText({ ...over, retreat: "deserted" }, -1), /^全員離線過久，全隊撤退/);
});

test("只有隊長在關卡進行中可以撤退", () => {
  assert.equal(canRetreat({ ended: false, phase: "fight" }, true), true);
  assert.equal(canRetreat({ ended: false, phase: "fight" }, false), false);
  assert.equal(canRetreat({ ended: false, phase: "rest" }, true), false);
  assert.equal(canRetreat({ ended: true, phase: "over" }, true), false);
});
