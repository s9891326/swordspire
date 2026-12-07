import assert from "node:assert/strict";
import { test } from "node:test";
import { equipmentGroups, durabilityText, equipmentRows, gearLines, itemTiles, levelText, loadoutTitle, profileSections, restLines, settlementLines, skillRows, skillText, statLines } from "../src/character.ts";
import type { Character, Equipment, GearView, Settlement } from "../src/protocol.ts";

const settlement: Settlement = {
  saved: true,
  exp: 20,
  coins: 12,
  items: [{ name: "狼皮", quantity: 1 }],
  used: [],
  proficiency: 15,
  level: 1,
  levels_gained: 0,
  points_gained: 0,
  unlocked: [],
};

test("結算列出收穫", () => {
  assert.deepEqual(settlementLines(settlement), ["經驗 +20・晶幣 +12・狼皮 ×1", "武器熟練度 +15"]);
});

test("升級與解鎖劍技另起一行", () => {
  const lines = settlementLines({ ...settlement, level: 2, levels_gained: 1, points_gained: 3, unlocked: ["三連突刺"] });
  assert.deepEqual(lines.slice(2), ["升到 2 級！獲得 3 點屬性點", "解鎖劍技：三連突刺"]);
});

const swordsman = {
  level: 1, exp: 0, exp_next: 60, hp: 200, sp: 100, attack: 8, defense: 4, strength: 4, agility: 10, vitality: 0, spirit: 0, luck: 0,
  proficiency: 20, skill_slots: 1, equipment: [],
  skills: [
    { id: "a", name: "甲", unlock_at: 0, unlocked: true, equipped: true },
    { id: "b", name: "乙", unlock_at: 20, unlocked: true, equipped: false },
    { id: "c", name: "丙", unlock_at: 60, unlocked: false, equipped: false },
  ],
  proficiencies: [{ weapon: { id: "rapier", name: "細劍" }, points: 20 }],
  record: { clears: 3, wipes: 1, highest_floor: 0, damage: 50, taken: 9, parries: 2, switches: 1 },
} as unknown as Character;

test("劍技欄可裝上卸下，欄位滿時不能再裝", () => {
  assert.equal(loadoutTitle(swordsman), "劍技欄 1/1");
  const [equipped, spare, locked] = skillRows(swordsman);
  assert.deepEqual(equipped.action, { label: "卸下", skills: [], disabled: false });
  assert.deepEqual(spare.action, { label: "裝上", skills: ["a", "b"], disabled: true });
  assert.equal(locked.action, undefined);
  assert.equal(skillRows({ ...swordsman, skill_slots: 4 })[1].action?.disabled, false);
});

test("角色資訊頁列出熟練度與戰鬥紀錄", () => {
  const sections = profileSections(swordsman);
  assert.deepEqual(sections.map((s) => s.title), ["屬性", "裝備", "熟練度", "戰鬥紀錄"]);
  assert.deepEqual(sections[2].lines, ["細劍 20", "鍛造 0"]);
  assert.equal(sections[3].lines[1], "尚未通過任何一關");
});

test("戰後統計標示自己", () => {
  const stats = [{ id: "p1", name: "小雪", damage: 10, parries: 1, taken: 5, switches: 0 }];
  assert.deepEqual(statLines(stats, "p1"), ["小雪（你）：傷害 10・招架 1・承傷 5・切換 0"]);
  assert.deepEqual(statLines(stats, "p2"), ["小雪：傷害 10・招架 1・承傷 5・切換 0"]);
});

test("保存失敗時不顯示收穫", () => {
  assert.deepEqual(settlementLines({ ...settlement, saved: false }), ["結算存檔失敗，這趟的收穫沒有保存。"]);
});

test("角色狀態文字", () => {
  const c = { level: 3, exp: 5, exp_next: 140, coins: 24, items: [] } as unknown as Character;
  assert.equal(levelText(c), "等級 3・經驗 5/140");
  assert.equal(levelText({ ...c, exp_next: 0 }), "等級 3・已滿級");
  assert.deepEqual(itemTiles(c), []);
  const skill = { id: "triple_thrust", name: "三連突刺", unlock_at: 20, unlocked: false };
  assert.equal(skillText(skill, 15), "三連突刺（熟練度 15/20）");
  assert.equal(skillText({ ...skill, unlocked: true }, 25), "三連突刺");
});

test("結算列出消耗的道具", () => {
  const lines = settlementLines({ ...settlement, used: [{ name: "回復藥水", quantity: 2 }] });
  assert.equal(lines.at(-1), "消耗：回復藥水 ×2");
});

test("裝備卡片與可用操作，停用的按鈕附原因", () => {
  const base = { attack: 0, defense: 0, strength: 0, agility: 0, enhance: 0 };
  const c = {
    equipment: [
      { ...base, id: 1, item: { id: "a", name: "護符" }, kind: "accessory", slot: "", strength: 2 },
      { ...base, id: 2, item: { id: "b", name: "護衣" }, kind: "body", slot: "body", defense: 2 },
      { ...base, id: 3, item: { id: "c", name: "細劍" }, kind: "main_hand", slot: "main_hand", attack: 8 },
    ],
  } as unknown as Character;
  assert.deepEqual(equipmentRows(c), [
    { id: 3, title: "細劍（主手）", details: ["攻擊 +8"], actions: [{ label: "卸下", slot: "", disabled: true }, { label: "鎖定", lock: true }], reason: "主手只能替換，不能卸下" },
    { id: 2, title: "護衣（身體）", details: ["防禦力 +2"], actions: [{ label: "卸下", slot: "" }, { label: "鎖定", lock: true }] },
    {
      id: 1,
      title: "護符（背包）",
      details: ["力量 +2"],
      actions: [
        { label: "放到飾品一", slot: "accessory_1" },
        { label: "放到飾品二", slot: "accessory_2" },
        { label: "鎖定", lock: true },
        { label: "分解", disabled: true },
      ],
      reason: "沒有可拆回的素材，不能分解",
    },
  ]);
  const gear = equipmentGroups(c);
  assert.deepEqual([gear.worn.map((r) => r.id), gear.stored.map((r) => r.id)], [[3, 2], [1]]);
});

test("背包格列出個數、朗讀名稱與提示內容", () => {
  const c = {
    items: [
      { id: "p", name: "回復藥水", kind: "consumable", description: "紅色藥水。", quantity: 3, sell_price: 10, stats: ["回復 HP 40%"] },
      { id: "j", name: "雜物", kind: "material", quantity: 1, sell_price: 0 },
    ],
  } as unknown as Character;
  assert.deepEqual(itemTiles(c), [
    { id: "p", locked: false, kind: "consumable", name: "回復藥水", count: "3", label: "回復藥水 ×3", lines: ["消耗品", "紅色藥水。", "回復 HP 40%", "收購價 每個 10 晶幣"] },
    { id: "j", locked: false, kind: "material", name: "雜物", count: "1", label: "雜物 ×1", lines: ["素材", "商店不收購"] },
  ]);
});

test("全滅時列出失去的收穫", () => {
  const lines = settlementLines({
    ...settlement, coins: 6, items: [], lost_coins: 6, lost_items: [{ name: "狼皮", quantity: 2 }],
  });
  assert.ok(lines.includes("全滅，失去本趟收穫：晶幣 6・狼皮 ×2"), lines.join("\n"));
});

test("整備點列出已入帳的經驗與尚未帶回的收穫", () => {
  const rest = {
    cleared: 1, next: 2, continue_at: 20,
    gained: { ...settlement, coins: 0, items: [], levels_gained: 1, level: 2 },
    haul: { coins: 12, items: [{ name: "狼皮", quantity: 1 }] },
  };
  assert.deepEqual(restLines(rest), [
    "經驗 +20（已入帳），升到 2 級！",
    "本趟收穫（回城才帶回，全滅會失去素材與一半晶幣）：晶幣 12・狼皮 ×1",
  ]);
  assert.deepEqual(restLines({ ...rest, gained: undefined }), [restLines(rest)[1]]);
});

test("裝備顯示稀有度與飾品特效，普通不標示", () => {
  const base = { attack: 0, defense: 0, strength: 0, agility: 0, enhance: 0 };
  const c = {
    equipment: [
      {
        ...base,
        id: 1,
        item: { id: "r", name: "反擊徽章" },
        kind: "accessory",
        slot: "accessory_1",
        strength: 1,
        rarity: "rare",
        effects: ["招架後 3.0 秒內攻擊 +25%"],
      },
      { ...base, id: 2, item: { id: "b", name: "護衣" }, kind: "body", slot: "body", defense: 2, rarity: "common", effects: [] },
    ],
  } as unknown as Character;
  assert.deepEqual(
    equipmentRows(c).map((r) => [r.title, ...r.details].join("・")),
    ["護衣（身體）・防禦力 +2", "【稀有】反擊徽章（飾品一）・力量 +1・招架後 3.0 秒內攻擊 +25%"],
  );
});

test("背包裡能分解的裝備列出可得素材", () => {
  const base = { attack: 0, defense: 0, strength: 0, agility: 0, enhance: 0, kind: "body", item: { id: "b", name: "護衣" } };
  const salvage = [{ item: { id: "wolf_pelt", name: "灰狼毛皮" }, quantity: 1 }];
  const rows = equipmentRows({ equipment: [{ ...base, id: 1, slot: "body", salvage }, { ...base, id: 2, slot: "", salvage }] } as unknown as Character);
  assert.deepEqual(rows[0]?.actions.map((x) => x.label), ["卸下", "鎖定"]);
  assert.deepEqual(rows[1]?.actions.map((x) => x.label), ["裝備", "鎖定", "分解"]);
  assert.deepEqual(rows[1]?.details, ["分解可得 灰狼毛皮 ×1"]);
  assert.equal(rows[1]?.reason, undefined);
});

test("武器顯示耐久，低耐久加警告，沒有耐久的裝備不顯示", () => {
  const sword = { id: 1, item: { id: "s", name: "鐵製細劍" }, kind: "main_hand", slot: "main_hand", attack: 8, defense: 0, strength: 0, agility: 0, enhance: 0, sell_price: 0 } as Equipment;
  assert.deepEqual(durabilityText(sword), []);
  assert.deepEqual(durabilityText({ ...sword, durability: { current: 1000, max: 1800, low: false } }), ["耐久 1,000／1,800"]);
  assert.deepEqual(durabilityText({ ...sword, durability: { current: 300, max: 1800, low: true } }), ["耐久 300／1,800 ⚠ 快要碎裂"]);
  const rows = equipmentRows({ equipment: [{ ...sword, durability: { current: 300, max: 1800, low: true } }] } as unknown as Character);
  assert.equal(rows[0]?.details[0], "耐久 300／1,800 ⚠ 快要碎裂");
});

test("耐久太低的武器仍可分解，只是拆不出素材", () => {
  const worn = { id: 5, item: { id: "s", name: "鐵製細劍" }, kind: "main_hand", slot: "", attack: 8, defense: 0, strength: 0, agility: 0, enhance: 0, sell_price: 20, salvage: [], can_salvage: true } as Equipment;
  const row = equipmentRows({ equipment: [worn] } as unknown as Character)[0];
  assert.deepEqual(row?.actions.at(-1), { label: "分解" });
  assert.ok(row?.details.includes("分解拆不出素材（耐久太低）"));
});

test("結算與整備點列出碎裂的武器與停下原因", () => {
  const lines = settlementLines({ ...settlement, broken: ["鐵製細劍"] });
  assert.ok(lines.includes("⚠ 武器碎裂，永久消失：鐵製細劍"), lines.join("\n"));
  const rest = { cleared: 1, next: 2, continue_at: 0, haul: { coins: 0, items: [] }, advance: { stages: 2, reason: "weapon" as const, coins: 0, items: [] } };
  assert.ok(restLines(rest)[0]?.includes("有武器碎裂了"), restLines(rest)[0]);
});

test("整備點的裝備列出武器耐久、副手與徒手狀態", () => {
  const gear: GearView = { weapon: { name: "鐵製細劍", durability: 200, max_durability: 1800, low: true }, off_hand: "木盾", spares: [] };
  assert.deepEqual(gearLines(gear), ["主手：鐵製細劍　耐久 200／1,800 ⚠ 快要碎裂", "副手：木盾"]);
  const bare: GearView = { weapon: { name: "拳頭", durability: 0, max_durability: 0, low: false, broken: true }, spares: [] };
  assert.deepEqual(gearLines(bare), ["主手：拳頭（沒有武器，無法使用劍技）"]);
});

test("鎖定的裝備可解鎖，不能分解", () => {
  const gear = { id: 7, item: { id: "s", name: "鐵劍" }, kind: "body", slot: "", attack: 0, defense: 1, strength: 0, agility: 0, enhance: 0, sell_price: 5, locked: true, salvage: [{ item: { id: "m", name: "皮" }, quantity: 1 }] } as Equipment;
  const row = equipmentRows({ equipment: [gear] } as unknown as Character)[0];
  assert.equal(row?.title.startsWith("🔒"), true);
  assert.deepEqual(row?.actions.filter((a) => a.lock !== undefined || a.label === "分解"), [{ label: "解鎖", lock: false }, { label: "分解", disabled: true }]);
});

test("整理：鎖定的排前面，依種類、數量、強化與名稱排序", () => {
  const item = (id: string, name: string, kind: string, quantity: number, locked = false) => ({ id, name, kind, quantity, locked, sell_price: 0 });
  const c = { items: [item("a", "乙素材", "material", 1), item("b", "丙藥水", "consumable", 9), item("c", "甲素材", "material", 5, true)] } as unknown as Character;
  const ids = (sort: "default" | "kind" | "count" | "name") => itemTiles(c, sort).map((t) => t.id);
  assert.deepEqual(ids("default"), ["a", "b", "c"]);
  assert.deepEqual(ids("kind"), ["c", "a", "b"]);
  assert.deepEqual(ids("count"), ["c", "b", "a"]);
  const gear = (id: number, enhance: number, rarity: string, kind: string, name: string) =>
    ({ id, enhance, rarity, kind, item: { id: name, name }, slot: "", attack: 0, defense: 0, strength: 0, agility: 0, sell_price: 0 }) as unknown as Equipment;
  const g = { equipment: [gear(1, 1, "common", "body", "護衣"), gear(2, 5, "common", "main_hand", "鐵劍"), gear(3, 0, "rare", "main_hand", "銀劍")] } as unknown as Character;
  const order = (sort: "default" | "kind" | "enhance" | "name") => equipmentGroups(g, sort).stored.map((r) => r.id);
  assert.deepEqual(order("default"), [1, 2, 3]);
  assert.deepEqual(order("kind"), [3, 2, 1]);
  assert.deepEqual(order("enhance"), [2, 1, 3]);
});
