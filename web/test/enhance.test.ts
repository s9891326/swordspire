import assert from "node:assert/strict";
import { test } from "node:test";
import { chanceText, directionText, enhanceCost, outcomeText, percent, successRate, weapons } from "../src/enhance.ts";
import type { Character, EnhanceDirection, EnhanceRules, Equipment } from "../src/protocol.ts";

const sharp: EnhanceDirection = { id: "sharp", name: "銳利", attack: 2, defense: 0, strength: 0, agility: 0, success_penalty: 0 };
const heavy: EnhanceDirection = { ...sharp, id: "heavy", name: "沉重", attack: 3, success_penalty: 0.1 };

const rules: EnhanceRules = {
  max_level: 2,
  levels: [
    { level: 1, success: 1, coins: 30 },
    { level: 2, success: 0.95, coins: 40 },
  ],
  boost: { item: { id: "beetle_shell", name: "岩甲蟲殼" }, per_item: 0.05, max_items: 4, owned: 2 },
  directions: [sharp, heavy],
};

test("方向加成與成功率減少的說明", () => {
  assert.equal(directionText(sharp), "攻擊 +2");
  assert.equal(directionText(heavy), "攻擊 +3、成功率 −10%");
  assert.equal(directionText({ ...sharp, attack: 0, defense: 1 }), "防禦力 +1");
});

test("預估成功率：輔助素材加成、方向減少、上下限與最高等級", () => {
  assert.equal(successRate(rules, 1, sharp, 0), 0.95);
  assert.equal(successRate(rules, 1, sharp, 1), 1);
  assert.equal(percent(successRate(rules, 1, heavy, 1) ?? 0), "90%");
  assert.equal(successRate(rules, 1, sharp, 99), 1); // 輔助素材超過上限只算 4 個
  assert.equal(successRate(rules, 2, sharp, 0), null);
});

test("結果訊息", () => {
  assert.equal(outcomeText("鐵製細劍", { success: true, rate: 1, level: 1 }), "鐵製細劍 強化成功，升到 +1。");
  assert.equal(outcomeText("鐵製細劍", { success: false, rate: 0.85, level: 0 }), "鐵製細劍 強化失敗（成功率 85%），降到 +0。");
});

test("只列出主手武器，已裝備的排前面", () => {
  const gear = (id: number, kind: Equipment["kind"], slot: Equipment["slot"]): Equipment => ({
    id, item: { id: `i${id}`, name: `裝備${id}` }, kind, slot, attack: 0, defense: 0, strength: 0, agility: 0,
    enhance: 0, sell_price: 0,
  });
  const c = { equipment: [gear(1, "main_hand", ""), gear(2, "body", "body"), gear(3, "main_hand", "main_hand")] } as unknown as Character;
  assert.deepEqual(weapons(c).map((e) => e.id), [3, 1]);
});

test("強化花費列出晶幣與輔助素材的持有／需要，不能強化時附原因", () => {
  assert.deepEqual(enhanceCost(rules, 1, 25, 2), { text: "持有／需要：晶幣 25／40・岩甲蟲殼 2／2", reason: "還差 15 晶幣" });
  assert.equal(enhanceCost(rules, 1, 40, 0).reason, "");
  assert.deepEqual(enhanceCost(rules, 2, 99, 0), { text: "", reason: "已達最高等級 +2" });
});

test("強化前的機率說明：成功率、失敗率與降級", () => {
  assert.equal(chanceText(6, 0.5), "強化到 +7：成功率 50%，失敗率 50%（失敗降 1 級到 +5，不會損毀）");
  assert.equal(chanceText(0, 0.85), "強化到 +1：成功率 85%，失敗率 15%（失敗維持 +0，不會損毀）");
});
