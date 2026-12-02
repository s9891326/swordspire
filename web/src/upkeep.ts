// 修理與分解 API 與顯示文字：不碰 DOM，供單元測試。費用與回收素材由伺服器算在裝備上。
import { post } from "./character.ts";
import type { Character, Equipment } from "./protocol.ts";

/** 修理一件裝備；equipmentId 為 0 代表全部有損耗的。 */
export function repair(equipmentId: number, requestId: string): Promise<Character> {
  return post("/api/repair", { request_id: requestId, equipment_id: equipmentId });
}

/** 分解背包裡的一件裝備。 */
export function dismantle(equipmentId: number, requestId: string): Promise<Character> {
  return post("/api/dismantle", { request_id: requestId, equipment_id: equipmentId });
}

/** 有損耗的裝備。 */
export function damaged(c: Character): Equipment[] {
  return c.equipment.filter((e) => (e.repair_cost ?? 0) > 0);
}

/** 全部修好的總費用。 */
export function repairAllCost(c: Character): number {
  return damaged(c).reduce((sum, e) => sum + (e.repair_cost ?? 0), 0);
}

/** 耐久說明，例如「耐久 100/240（損壞）」。 */
export function durabilityText(e: Equipment): string {
  return `耐久 ${e.durability}/${e.max_durability}${e.durability <= 0 ? "（損壞）" : ""}`;
}

/** 分解可拆回的素材，例如「灰狼獠牙 ×1、岩甲蟲殼 ×1」；不能分解回傳空字串。 */
export function salvageText(e: Equipment): string {
  return (e.salvage ?? []).map((s) => `${s.item.name} ×${s.quantity}`).join("、");
}
