// 武器強化 API 與顯示文字：不碰 DOM，供單元測試。成功率與結果一律由伺服器判定，這裡只做預估顯示。
import { post } from "./character.ts";
import type { Character, EnhanceDirection, EnhanceOutcome, EnhanceRules, Equipment } from "./protocol.ts";

export async function fetchEnhanceRules(): Promise<EnhanceRules> {
  const response = await fetch("/api/enhance");
  const body = (await response.json().catch(() => ({}))) as Partial<EnhanceRules> & { message?: string };
  if (!response.ok || !body.levels) throw new Error(body.message ?? "無法連到伺服器");
  return body as EnhanceRules;
}

/** 強化一次；回應是角色，首次執行時多一個 result。 */
export function enhance(
  equipmentId: number,
  direction: string,
  boosters: number,
  requestId: string,
): Promise<Character & { result?: EnhanceOutcome }> {
  return post("/api/enhance", {
    request_id: requestId,
    equipment_id: equipmentId,
    direction,
    boosters,
  }) as Promise<Character & { result?: EnhanceOutcome }>;
}

/** 方向每級的加成說明，例如「攻擊 +3、成功率 −10%」。 */
export function directionText(d: EnhanceDirection): string {
  const parts = [
    d.attack && `攻擊 +${d.attack}`,
    d.defense && `防禦 +${d.defense}`,
    d.strength && `力量 +${d.strength}`,
    d.agility && `敏捷 +${d.agility}`,
    d.durability && `耐久 +${d.durability}`,
    d.success_penalty && `成功率 −${Math.round(d.success_penalty * 100)}%`,
  ].filter(Boolean);
  return parts.join("、");
}

/** 預估成功率（0～1），規則與伺服器相同；已達最高等級回傳 null。 */
export function successRate(rules: EnhanceRules, level: number, direction: EnhanceDirection, boosters: number): number | null {
  const base = rules.levels[level];
  if (!base) return null;
  const rate = base.success + rules.boost.per_item * Math.min(boosters, rules.boost.max_items) - direction.success_penalty;
  return Math.min(1, Math.max(0, rate));
}

export function percent(rate: number): string {
  return `${Math.round(rate * 100)}%`;
}

/** 可強化的武器：主手裝備，已裝備的排前面。 */
export function weapons(c: Character): Equipment[] {
  return c.equipment.filter((e) => e.kind === "main_hand").sort((a, b) => Number(b.slot !== "") - Number(a.slot !== ""));
}

/** 強化結果的訊息。 */
export function outcomeText(name: string, r: EnhanceOutcome): string {
  return r.success
    ? `${name} 強化成功，升到 +${r.level}。`
    : `${name} 強化失敗（成功率 ${percent(r.rate)}），降到 +${r.level}。`;
}
