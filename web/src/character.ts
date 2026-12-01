// 角色 API 與顯示文字：不碰 DOM，供單元測試。能力值與屬性點一律由伺服器計算。
import type { Character, Settlement } from "./protocol.ts";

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

async function post(path: string, body: object): Promise<Character> {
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
  return `晶幣 ${c.coins}・素材：${items || "無"}`;
}

/** 戰鬥結束後要顯示的結算內容，每項一行。 */
export function settlementLines(s: Settlement): string[] {
  if (!s.saved) return ["結算存檔失敗，這場的收穫沒有保存。"];
  const gains = [`經驗 +${s.exp}`, `晶幣 +${s.coins}`, ...s.items.map((i) => `${i.name} ×${i.quantity}`)];
  const lines = [gains.join("・"), `武器熟練度 +${s.proficiency}`];
  if (s.levels_gained > 0) lines.push(`升到 ${s.level} 級！獲得 ${s.points_gained} 點屬性點`);
  if (s.unlocked.length > 0) lines.push(`解鎖劍技：${s.unlocked.join("、")}`);
  return lines;
}
