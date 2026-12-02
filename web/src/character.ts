// 角色 API 與顯示文字：不碰 DOM，供單元測試。能力值與屬性點一律由伺服器計算。
import type { Character, Equipment, Intermission, Settlement, Slot } from "./protocol.ts";

/** 目前帳號的角色；尚未建立時回傳 null。 */
export async function fetchCharacter(): Promise<Character | null> {
  const response = await fetch("/api/character");
  if (response.status === 404) return null;
  return readCharacter(response);
}

export function createCharacter(name: string, weapon: string): Promise<Character> {
  return post("/api/character", { name, weapon });
}

export function allocate(points: { strength?: number; agility?: number }): Promise<Character> {
  return post("/api/character/attributes", points);
}

/** 把裝備放進欄位；slot 為空字串時卸下。 */
export function equip(equipmentId: number, slot: Slot | ""): Promise<Character> {
  return post("/api/character/equipment", { equipment_id: equipmentId, slot });
}

export async function post(path: string, body: object): Promise<Character> {
  const response = await fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  return readCharacter(response);
}

/** 伺服器拒絕時丟出可直接顯示的訊息。 */
async function readCharacter(response: Response): Promise<Character> {
  // 代理或伺服器故障時內文可能不是 JSON。
  const body = (await response.json().catch(() => ({}))) as Partial<Character> & { message?: string };
  if (!response.ok || !body.name) throw new Error(body.message ?? "無法連到伺服器");
  return body as Character;
}

export function levelText(c: Character): string {
  const exp = c.exp_next > 0 ? `經驗 ${c.exp}/${c.exp_next}` : "已滿級";
  return `等級 ${c.level}・${exp}`;
}

export function skillText(skill: Character["skills"][number], proficiency: number): string {
  return skill.unlocked ? skill.name : `${skill.name}（熟練度 ${proficiency}/${skill.unlock_at}）`;
}

export function itemsText(c: Character): string {
  const items = c.items.map((i) => `${i.name} ×${i.quantity}`).join("、");
  return `晶幣 ${c.coins}・道具：${items || "無"}`;
}

export const slotNames: Record<Slot, string> = {
  main_hand: "主手",
  off_hand: "副手",
  body: "身體",
  accessory_1: "飾品一",
  accessory_2: "飾品二",
};

const rarityNames = { common: "普通", fine: "精良", rare: "稀有", epic: "史詩", legendary: "傳說" };

export interface EquipmentRow {
  id: number;
  text: string;
  actions: { label: string; slot: Slot | "" }[];
}

/** 裝備列表：穿著的依裝備欄順序排在前面，背包裡的依取得順序。 */
export function equipmentRows(c: Character): EquipmentRow[] {
  const order = Object.keys(slotNames);
  const rank = (e: Equipment) => (e.slot ? order.indexOf(e.slot) : order.length);
  return [...c.equipment]
    .sort((a, b) => rank(a) - rank(b) || a.id - b.id)
    .map((e) => ({ id: e.id, text: equipmentLabel(e), actions: equipmentActions(e) }));
}

export function equipmentLabel(e: Equipment): string {
  const bonuses = [
    ["攻擊", e.attack],
    ["防禦", e.defense],
    ["力量", e.strength],
    ["敏捷", e.agility],
  ]
    .filter(([, value]) => value !== 0)
    .map(([name, value]) => `${name} +${value}`);
  const grade = e.rarity && e.rarity !== "common" ? `【${rarityNames[e.rarity]}】` : "";
  const name = `${grade}${e.enhance > 0 ? `${e.item.name} +${e.enhance}` : e.item.name}`;
  const place = e.slot ? slotNames[e.slot] : "背包";
  const quality = e.quality !== undefined && e.quality !== 100 ? [`品質 ${e.quality}%`] : [];
  return [`［${place}］${name}`, ...quality, ...bonuses, ...(e.effects ?? []), `耐久 ${e.durability}/${e.max_durability}`].join("・");
}

/** 部位與武器是否相符由伺服器判定；主手只能替換，不能卸下。 */
function equipmentActions(e: Equipment): EquipmentRow["actions"] {
  if (e.slot === "main_hand") return [];
  const targets: Slot[] = e.kind === "accessory" ? ["accessory_1", "accessory_2"] : [e.kind];
  const moves = targets
    .filter((slot) => slot !== e.slot)
    .map((slot) => ({ label: e.kind === "accessory" ? `放到${slotNames[slot]}` : "裝備", slot }));
  return e.slot ? [...moves, { label: "卸下", slot: "" }] : moves;
}

/** 戰鬥結束後要顯示的結算內容，每項一行。 */
export function settlementLines(s: Settlement): string[] {
  if (!s.saved) return ["結算存檔失敗，這趟的收穫沒有保存。"];
  const gains = [`經驗 +${s.exp}`, `晶幣 +${s.coins}`, ...s.items.map((i) => `${i.name} ×${i.quantity}`)];
  const lines = [gains.join("・"), `武器熟練度 +${s.proficiency}`];
  if ((s.lost_coins ?? 0) > 0 || (s.lost_items ?? []).length > 0) {
    const lost = [`晶幣 ${s.lost_coins ?? 0}`, ...(s.lost_items ?? []).map((i) => `${i.name} ×${i.quantity}`)];
    lines.push(`全滅，失去本趟收穫：${lost.join("・")}`);
  }
  lines.push(...wearLines(s));
  if (s.used.length > 0) lines.push(`消耗：${s.used.map((i) => `${i.name} ×${i.quantity}`).join("、")}`);
  if (s.levels_gained > 0) lines.push(`升到 ${s.level} 級！獲得 ${s.points_gained} 點屬性點`);
  if (s.unlocked.length > 0) lines.push(`解鎖劍技：${s.unlocked.join("、")}`);
  return lines;
}

/** 整備點的收穫，每項一行：這一關已入帳的經驗，以及回城才會帶回的晶幣與素材。 */
export function restLines(rest: Intermission): string[] {
  const lines: string[] = [];
  const gained = rest.gained;
  if (gained?.saved) {
    const exp = `經驗 +${gained.exp}（已入帳）`;
    lines.push(gained.levels_gained > 0 ? `${exp}，升到 ${gained.level} 級！` : exp);
    lines.push(...wearLines(gained));
  }
  const haul = [`晶幣 ${rest.haul.coins}`, ...rest.haul.items.map((i) => `${i.name} ×${i.quantity}`)];
  lines.push(`本趟收穫（回城才帶回，全滅會失去素材與一半晶幣）：${haul.join("・")}`);
  return lines;
}

/** 武器耐久的消耗與剩餘；耐久歸零時提醒攻擊力減半。 */
export function wearLines(s: Settlement): string[] {
  if (!s.max_durability || !s.wear) return [];
  const line = `武器耐久 -${s.wear}（剩 ${s.durability ?? 0}/${s.max_durability}）`;
  return (s.durability ?? 0) > 0 ? [line] : [line, "武器損壞！下次出發攻擊力減半，請換一把武器"];
}
