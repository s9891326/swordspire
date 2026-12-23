// 角色 API 與顯示文字：不碰 DOM，供單元測試。能力值與屬性點一律由伺服器計算。
import { num } from "./format.ts";
import type { Character, Equipment, GearView, Intermission, Settlement, Slot, Stat, StageEvent } from "./protocol.ts";
import { stageName } from "./tower.ts";
import { request } from "./transport.ts";
import { unreachable } from "./edition.ts";

/** 目前帳號的角色；尚未建立時回傳 null。 */
export async function fetchCharacter(): Promise<Character | null> {
  const response = await request("/api/character");
  if (response.status === 404) return null;
  return readCharacter(response);
}

export function createCharacter(name: string, weapon: string): Promise<Character> {
  return post("/api/character", { name, weapon });
}

export type Attribute = "strength" | "agility" | "vitality" | "spirit" | "luck";

export function allocate(points: Partial<Record<Attribute, number>>): Promise<Character> {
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
  const response = await request(path, {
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
  if (!response.ok || !body.name) throw new Error(body.message ?? unreachable);
  return body as Character;
}

export function levelText(c: Character): string {
  const exp = c.exp_next > 0 ? `經驗 ${num(c.exp)}/${num(c.exp_next)}` : "已滿級";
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
  /** 按鈕停用的原因。 */
  reason?: string;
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
    const row = { text: s.equipped ? `★ ${text}` : text, locked: false, action };
    return action.disabled ? { ...row, reason: "劍技欄已滿，先卸下一招" } : row;
  });
}

export function loadoutTitle(c: Character): string {
  const count = c.skills.filter((s) => s.equipped).length;
  const note = count === 0 ? "：只會使用普通攻擊" : "";
  return `劍技欄 ${count}/${c.skill_slots}${note}`;
}

/** 戰鬥數值表最前面的基本數值：HP、SP、攻擊力、防禦力，沒有上限。 */
export function baseStats(c: Character): { name: string; value: string; cap: string; note: string }[] {
  return [
    { name: "HP", value: num(c.hp), cap: "", note: "生命值，歸零就倒下。體力每點增加最大 HP。" },
    { name: "SP", value: num(c.sp), cap: "", note: "施放劍技與防禦消耗的點數。精神每點增加最大 SP。" },
    { name: "攻擊力", value: num(c.attack), cap: "", note: "傷害公式的基礎，含武器、裝備與力量的加成。" },
    { name: "防禦力", value: num(c.defense), cap: "", note: "減少承受的傷害，含裝備與體力的加成。" },
  ];
}

/** 角色資訊頁的各段內容。 */
export function profileSections(c: Character): { title: string; lines: string[] }[] {
  const worn = sortedEquipment(c).filter((e) => e.slot);
  const r = c.record;
  return [
    { title: "裝備", lines: worn.map(equipmentLabel) },
    {
      title: "熟練度",
      lines: [...c.proficiencies.map((p) => `${p.weapon.name} ${p.points}`), `鍛造 ${c.forging ?? 0}`],
    },
    {
      title: "戰鬥紀錄",
      lines: [
        `通過關卡 ${r.clears}・全滅 ${r.wipes}`,
        r.highest_floor > 0 ? `最高通過${stageName(r.highest_floor)}` : "尚未通過任何一關",
        `造成傷害 ${num(r.damage)}・承受傷害 ${num(r.taken)}`,
        `招架成功 ${r.parries}・切換接手 ${r.switches}`,
      ],
    },
  ];
}

/** 戰後統計，每位隊員一行；自己的那行加註。 */
export function statLines(stats: Stat[], you: string): string[] {
  return stats.map(
    (s) =>
      `${s.name}${s.id === you ? "（你）" : ""}：傷害 ${num(s.damage)}・招架 ${s.parries}・承傷 ${num(s.taken)}・切換 ${s.switches}`,
  );
}

export const kindNames = { material: "素材", consumable: "消耗品", equipment: "裝備" } as const;

export interface ItemTile {
  id: string;
  kind: Character["items"][number]["kind"];
  name: string;
  /** 格子右下角的持有個數。 */
  count: string;
  /** 已鎖定：不能賣出，也不會被製作與強化消耗。 */
  locked: boolean;
  /** 格子的朗讀名稱。 */
  label: string;
  /** 提示框內名稱以下的各行：類別、說明、效果與收購價。 */
  lines: string[];
}

export type PackSort = "default" | "kind" | "count" | "name";
export type GearSort = "default" | "kind" | "enhance" | "name";

export const packSortNames: Record<PackSort, string> = { default: "取得順序", kind: "依種類", count: "依數量", name: "依名稱" };
export const gearSortNames: Record<GearSort, string> = { default: "取得順序", kind: "依部位與稀有度", enhance: "依強化等級", name: "依名稱" };

const zh = (a: string, b: string) => a.localeCompare(b, "zh-Hant");
const rarityRank = (e: Equipment) => Object.keys(rarityNames).indexOf(e.rarity ?? "common");

/** 整理後的順序；排序時鎖定的排在最前面，「取得順序」維持伺服器給的順序。 */
export function sortItems(items: Character["items"], sort: PackSort): Character["items"] {
  if (sort === "default") return items;
  const kinds = Object.keys(kindNames);
  const by = {
    kind: (a: (typeof items)[number], b: (typeof items)[number]) => kinds.indexOf(a.kind) - kinds.indexOf(b.kind) || zh(a.name, b.name),
    count: (a: (typeof items)[number], b: (typeof items)[number]) => b.quantity - a.quantity || zh(a.name, b.name),
    name: (a: (typeof items)[number], b: (typeof items)[number]) => zh(a.name, b.name),
  }[sort];
  return [...items].sort((a, b) => Number(b.locked ?? false) - Number(a.locked ?? false) || by(a, b));
}

export function sortGear(gear: Equipment[], sort: GearSort): Equipment[] {
  if (sort === "default") return gear;
  const slots = ["main_hand", "off_hand", "body", "accessory"];
  const by = {
    kind: (a: Equipment, b: Equipment) =>
      slots.indexOf(a.kind) - slots.indexOf(b.kind) || rarityRank(b) - rarityRank(a) || b.enhance - a.enhance || zh(a.item.name, b.item.name),
    enhance: (a: Equipment, b: Equipment) => b.enhance - a.enhance || rarityRank(b) - rarityRank(a) || zh(a.item.name, b.item.name),
    name: (a: Equipment, b: Equipment) => zh(a.item.name, b.item.name) || b.enhance - a.enhance,
  }[sort];
  return [...gear].sort((a, b) => Number(b.locked ?? false) - Number(a.locked ?? false) || by(a, b));
}

/** 鎖定或解鎖一件裝備（equipment_id）或一種道具（item_id）。 */
export function setLock(target: { equipmentId: number } | { itemId: string }, locked: boolean): Promise<Character> {
  const body = "itemId" in target ? { item_id: target.itemId } : { equipment_id: target.equipmentId };
  return post("/api/character/lock", { ...body, locked });
}

/** 背包裡的素材與消耗品，一種一格。 */
export function itemTiles(c: Character, sort: PackSort = "default"): ItemTile[] {
  return sortItems(c.items, sort).map((i) => ({
    id: i.id,
    locked: i.locked ?? false,
    kind: i.kind,
    name: i.name,
    count: num(i.quantity),
    label: `${i.locked ? "已鎖定・" : ""}${i.name} ×${num(i.quantity)}`,
    lines: [
      kindNames[i.kind],
      ...(i.description ? [i.description] : []),
      ...(i.stats?.length ? [i.stats.join("・")] : []),
      i.sell_price > 0 ? `收購價 每個 ${num(i.sell_price)} 晶幣` : "商店不收購",
    ],
  }));
}

export const slotNames: Record<Slot, string> = {
  main_hand: "主手",
  off_hand: "副手",
  body: "身體",
  accessory_1: "飾品一",
  accessory_2: "飾品二",
};

export const rarityNames = { common: "普通", fine: "精良", rare: "稀有", epic: "史詩", legendary: "傳說" };

export interface EquipmentAction {
  label: string;
  /** 要放進的欄位，空字串為卸下；分解沒有這個欄位。 */
  slot?: Slot | "";
  /** 鎖定或解鎖，值是要設成的狀態。 */
  lock?: boolean;
  disabled?: boolean;
}

export interface EquipmentRow {
  id: number;
  title: string;
  details: string[];
  actions: EquipmentAction[];
  /** 有按鈕停用時的原因。 */
  reason?: string;
}

function sortedEquipment(c: Character): Equipment[] {
  const order = Object.keys(slotNames);
  const rank = (e: Equipment) => (e.slot ? order.indexOf(e.slot) : order.length);
  return [...c.equipment].sort((a, b) => rank(a) - rank(b) || a.id - b.id);
}

/** 裝備卡片：穿著的依裝備欄順序排在前面，背包裡的依取得順序。 */
export function equipmentRows(c: Character): EquipmentRow[] {
  return sortedEquipment(c).map(equipmentRow);
}

/** 背包裡的裝備要不要依整理方式重排。 */
export function storedGear(c: Character, sort: GearSort): Equipment[] {
  return sortGear(sortedEquipment(c).filter((e) => !e.slot), sort);
}

/** 裝備分頁分成身上與背包兩區，各自維持 equipmentRows 的順序。 */
export function equipmentGroups(c: Character, sort: GearSort = "default"): { worn: EquipmentRow[]; stored: EquipmentRow[] } {
  return {
    worn: sortedEquipment(c).filter((e) => e.slot).map(equipmentRow),
    stored: storedGear(c, sort).map(equipmentRow),
  };
}

function equipmentRow(e: Equipment): EquipmentRow {
  const locked = e.locked ?? false;
  const lock: EquipmentAction = { label: locked ? "解鎖" : "鎖定", lock: !locked };
  const actions = [...equipmentActions(e), lock];
  const details = equipmentDetails(e);
  const row = { id: e.id, title: `${locked ? "🔒 " : ""}${equipmentTitle(e)}（${placeName(e)}）`, details, actions };
  if (e.slot === "main_hand") return { ...row, reason: "主手只能替換，不能卸下" };
  if (e.slot) return row;
  const back = salvageText(e);
  const can = e.can_salvage ?? back !== "";
  if (locked) return { ...row, details: [...details, back ? `分解可得 ${back}` : "分解拆不出素材"], actions: [...actions, { label: "分解", disabled: true }], reason: "已鎖定，解鎖後才能分解或賣出" };
  if (can && !back) return { ...row, details: [...details, "分解拆不出素材（耐久太低）"], actions: [...actions, { label: "分解" }] };
  if (!can) return { ...row, actions: [...actions, { label: "分解", disabled: true }], reason: "沒有可拆回的素材，不能分解" };
  return { ...row, details: [...details, `分解可得 ${back}`], actions: [...actions, { label: "分解" }] };
}

export function placeName(e: Equipment): string {
  return e.slot ? slotNames[e.slot] : "背包";
}

/** 分解可拆回的素材，例如「灰狼獠牙 ×1、花苞硬萼 ×1」；不能分解回傳空字串。 */
export function salvageText(e: Equipment): string {
  return (e.salvage ?? []).map((s) => `${s.item.name} ×${s.quantity}`).join("、");
}

/** 分解背包裡的一件裝備。 */
export function dismantle(equipmentId: number, requestId: string): Promise<Character> {
  return post("/api/dismantle", { request_id: requestId, equipment_id: equipmentId });
}

/** 裝備的名稱：命名鑄造的武器顯示「名字」（道具名）；實際能力值在下方的屬性列。 */
export function equipmentName(e: Equipment): string {
  return e.forged ? `「${e.forged.name}」（${e.item.name}）` : e.item.name;
}

/** 稀有度、名稱與強化等級。 */
export function equipmentTitle(e: Equipment): string {
  const grade = e.rarity && e.rarity !== "common" ? `【${rarityNames[e.rarity]}】` : "";
  return `${grade}${equipmentName(e)}${e.enhance > 0 ? ` +${e.enhance}` : ""}`;
}

/** 裝備的屬性：品質、能力加成、特效與製作者署名。 */
export function equipmentDetails(e: Equipment): string[] {
  const bonuses = [
    ["攻擊", e.attack],
    ["防禦力", e.defense],
    ["力量", e.strength],
    ["敏捷", e.agility],
  ]
    .filter(([, value]) => value !== 0)
    .map(([name, value]) => `${name} +${value}`);
  const quality = e.quality !== undefined && e.quality !== 100 ? [`品質 ${e.quality}%`] : [];
  const maker = e.maker ? [`製作者 ${e.maker}`] : [];
  return [...durabilityText(e), ...quality, ...bonuses, ...(e.effects ?? []), ...maker];
}

/** 武器的耐久「耐久 目前／上限」，低於門檻時加警告；沒有耐久的裝備回傳空陣列。 */
export function durabilityText(e: Equipment): string[] {
  const d = e.durability;
  if (!d) return [];
  return [`耐久 ${num(d.current)}／${num(d.max)}${d.low ? " ⚠ 快要碎裂" : ""}`];
}

export function equipmentLabel(e: Equipment): string {
  return [`［${placeName(e)}］${equipmentTitle(e)}`, ...equipmentDetails(e)].join("・");
}

/** 部位與武器是否相符由伺服器判定；主手只能替換，不能卸下。 */
function equipmentActions(e: Equipment): EquipmentAction[] {
  if (e.slot === "main_hand") return [{ label: "卸下", slot: "", disabled: true }];
  const targets: Slot[] = e.kind === "accessory" ? ["accessory_1", "accessory_2"] : [e.kind];
  const moves = targets
    .filter((slot) => slot !== e.slot)
    .map((slot) => ({ label: e.kind === "accessory" ? `放到${slotNames[slot]}` : "裝備", slot }));
  return e.slot ? [...moves, { label: "卸下", slot: "" }] : moves;
}

/** 戰鬥結束後要顯示的結算內容，每項一行。 */
export function settlementLines(s: Settlement): string[] {
  if (!s.saved) return ["結算存檔失敗，這趟的收穫沒有保存。"];
  const gains = [`經驗 +${num(s.exp)}`, `晶幣 +${num(s.coins)}`, ...s.items.map((i) => `${i.name} ×${i.quantity}`)];
  const lines = [gains.join("・"), `武器熟練度 +${s.proficiency}`];
  if ((s.lost_coins ?? 0) > 0 || (s.lost_items ?? []).length > 0) {
    const lost = [`晶幣 ${num(s.lost_coins ?? 0)}`, ...(s.lost_items ?? []).map((i) => `${i.name} ×${i.quantity}`)];
    lines.push(`失去本趟收穫：${lost.join("・")}`);
  }
  if (s.used.length > 0) lines.push(`消耗：${s.used.map((i) => `${i.name} ×${i.quantity}`).join("、")}`);
  if (s.levels_gained > 0) lines.push(`升到 ${s.level} 級！獲得 ${s.points_gained} 點屬性點`);
  if (s.unlocked.length > 0) lines.push(`解鎖劍技：${s.unlocked.join("、")}`);
  if ((s.broken ?? []).length > 0) lines.push(`⚠ 武器碎裂，永久消失：${(s.broken ?? []).join("、")}`);
  return lines;
}

/** 關卡間事件的敘述與對自己的影響。 */
export function eventLine(e: StageEvent): string {
  const signed = (label: string, n: number) => (n === 0 ? [] : [`${label} ${n > 0 ? "+" : ""}${num(n)}`]);
  const effects = [...signed("晶幣", e.coins), ...e.items.map((i) => `${i.name} ×${i.quantity}`), ...signed("HP", e.hp), ...signed("SP", e.sp)];
  return effects.length > 0 ? `${e.line}：${effects.join("・")}` : e.line;
}

/** 整備點的收穫，每項一行：這一關已入帳的經驗，以及回城才會帶回的晶幣與素材。 */
const stopReasons = {
  done: "已推進到指定關數",
  boss: "打倒了 BOSS",
  top: "已到本層最後一關",
  low_hp: "有隊員 HP 過低",
  timeout: "戰鬥拖得太久",
  weapon: "有武器碎裂了",
  weapon_low: "有隊員武器耐久過低",
  boss_next: "下一關是 BOSS，由隊長決定是否開打",
};

/** 整備點的裝備：目前的武器與耐久、副手。 */
export function gearLines(gear: GearView): string[] {
  const w = gear.weapon;
  const weapon = w.broken
    ? `主手：${w.name}（沒有武器，無法使用劍技）`
    : `主手：${w.name}　耐久 ${num(w.durability)}／${num(w.max_durability)}${w.low ? " ⚠ 快要碎裂" : ""}`;
  return [weapon, ...(gear.off_hand ? [`副手：${gear.off_hand}`] : [])];
}

export function restLines(rest: Intermission): string[] {
  const lines: string[] = [];
  const advance = rest.advance;
  if (advance) {
    const got = [`晶幣 +${num(advance.coins)}`, ...advance.items.map((i) => `${i.name} ×${i.quantity}`)];
    lines.push(`連續推進 ${advance.stages} 關，停下原因：${stopReasons[advance.reason]}`, `期間收穫：${got.join("・")}`);
  }
  const gained = rest.gained;
  if (gained?.saved && gained.levels_gained > 0) lines.push(`升到 ${gained.level} 級！`);
  const haul = [`晶幣 ${num(rest.haul.coins)}`, ...rest.haul.items.map((i) => `${i.name} ×${i.quantity}`)];
  lines.push(`本趟收穫（回城才帶回，全滅會失去素材與一半晶幣）：${haul.join("・")}`);
  return lines;
}
