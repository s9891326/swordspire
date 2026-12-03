// 角色 API 與顯示文字：不碰 DOM，供單元測試。能力值與屬性點一律由伺服器計算。
import type { Character, Equipment, Intermission, Settlement, Slot, Stat, StageEvent } from "./protocol.ts";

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

/** 設定目前武器的劍技欄；空陣列代表只用普通攻擊。 */
export function setLoadout(skills: string[]): Promise<Character> {
  return post("/api/character/skills", { skills });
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

export interface SkillRow {
  text: string;
  locked: boolean;
  /** 裝上或卸下後的完整劍技欄；未解鎖時沒有按鈕。 */
  action?: { label: string; skills: string[]; disabled: boolean };
}

/** 劍技欄列表：已解鎖的劍技可裝上或卸下，欄位滿時不能再裝。 */
export function skillRows(c: Character): SkillRow[] {
  const equipped = c.skills.filter((s) => s.equipped).map((s) => s.id);
  return c.skills.map((s) => {
    const text = skillText(s, c.proficiency);
    if (!s.unlocked) return { text, locked: true };
    const action = s.equipped
      ? { label: "卸下", skills: equipped.filter((id) => id !== s.id), disabled: false }
      : { label: "裝上", skills: [...equipped, s.id], disabled: equipped.length >= c.skill_slots };
    return { text: s.equipped ? `★ ${text}` : text, locked: false, action };
  });
}

export function loadoutTitle(c: Character): string {
  const count = c.skills.filter((s) => s.equipped).length;
  const note = count === 0 ? "：只會使用普通攻擊" : "";
  return `劍技欄 ${count}/${c.skill_slots}${note}`;
}

/** 角色資訊頁的各段內容。 */
export function profileSections(c: Character): { title: string; lines: string[] }[] {
  const worn = equipmentRows(c).filter((row) => c.equipment.some((e) => e.id === row.id && e.slot));
  const r = c.record;
  return [
    {
      title: "屬性",
      lines: [levelText(c), `HP ${c.hp}・SP ${c.sp}`, `武器攻擊力 ${c.attack}・防禦 ${c.defense}`, `力量 ${c.strength}・敏捷 ${c.agility}`],
    },
    { title: "裝備", lines: worn.map((row) => row.text) },
    {
      title: "熟練度",
      lines: [...c.proficiencies.map((p) => `${p.weapon.name} ${p.points}`), `鍛造 ${c.forging ?? 0}`],
    },
    {
      title: "戰鬥紀錄",
      lines: [
        `通過關卡 ${r.clears}・全滅 ${r.wipes}`,
        r.highest_floor > 0 ? `最高通過第 ${r.highest_floor} 層` : "尚未通過任何一層",
        `造成傷害 ${r.damage}・承受傷害 ${r.taken}`,
        `招架成功 ${r.parries}・切換接手 ${r.switches}`,
      ],
    },
  ];
}

/** 戰後統計，每位隊員一行；自己的那行加註。 */
export function statLines(stats: Stat[], you: string): string[] {
  return stats.map(
    (s) =>
      `${s.name}${s.id === you ? "（你）" : ""}：傷害 ${s.damage}・招架 ${s.parries}・承傷 ${s.taken}・切換 ${s.switches}`,
  );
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

/** 關卡間事件的敘述與對自己的影響。 */
export function eventLine(e: StageEvent): string {
  const signed = (label: string, n: number) => (n === 0 ? [] : [`${label} ${n > 0 ? "+" : ""}${n}`]);
  const effects = [...signed("晶幣", e.coins), ...e.items.map((i) => `${i.name} ×${i.quantity}`), ...signed("HP", e.hp), ...signed("SP", e.sp)];
  return effects.length > 0 ? `${e.line}：${effects.join("・")}` : e.line;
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
  if (rest.event) lines.push(eventLine(rest.event));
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
