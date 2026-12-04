// 商店 API 與顯示文字：不碰 DOM，供單元測試。價格與可否買賣一律由伺服器判定。
import { equipmentLabel, post } from "./character.ts";
import type { Character, ShopItem } from "./protocol.ts";

/** 商店販售的道具。 */
export async function fetchShop(): Promise<ShopItem[]> {
  const response = await fetch("/api/shop");
  const body = (await response.json().catch(() => ({}))) as { items?: ShopItem[]; message?: string };
  if (!response.ok || !body.items) throw new Error(body.message ?? "無法連到伺服器");
  return body.items;
}

export function buy(itemId: string, quantity: number, requestId: string): Promise<Character> {
  return post("/api/shop/buy", { request_id: requestId, item_id: itemId, quantity });
}

export function sellItem(itemId: string, quantity: number, requestId: string): Promise<Character> {
  return post("/api/shop/sell", { request_id: requestId, item_id: itemId, quantity });
}

export function sellEquipment(equipmentId: number, requestId: string): Promise<Character> {
  return post("/api/shop/sell", { request_id: requestId, equipment_id: equipmentId });
}

/**
 * 買賣的請求編號。連線中斷時不知道伺服器有沒有收到，同一個動作重試要沿用同一個編號，
 * 伺服器才不會重複扣款；收到伺服器的回應（成功或拒絕）後下一次動作換新編號。
 */
export class RequestIds {
  private key = "";
  private id = "";

  private readonly generate: () => string;

  constructor(generate: () => string = () => crypto.randomUUID()) {
    this.generate = generate;
  }

  /** 取得這個動作的請求編號。 */
  next(key: string): string {
    if (key !== this.key || this.id === "") {
      this.key = key;
      this.id = this.generate();
    }
    return this.id;
  }

  /** 伺服器已回應，下一次動作換新編號。 */
  settled(): void {
    this.key = "";
    this.id = "";
  }
}

export interface ShopRow {
  /** 商店的道具 ID 或背包裡的裝備編號。 */
  key: string;
  /** 賣出裝備時的裝備編號。 */
  equipmentId?: number;
  text: string;
  actions: { label: string; quantity: number; disabled?: boolean }[];
}

const kindNames = { material: "素材", consumable: "消耗品", equipment: "裝備" } as const;

/** 商店販售的列表；買不起的停用按鈕並標示還差多少。 */
export function buyRows(items: ShopItem[], c: Character): ShopRow[] {
  return items.map((item) => {
    const short = item.price - c.coins;
    const text = `${item.name}（${kindNames[item.kind]}）・${item.price} 晶幣`;
    return {
      key: item.id,
      text: short > 0 ? `${text}・還差 ${short} 晶幣` : text,
      actions: [{ label: "買 1", quantity: 1, disabled: short > 0 }],
    };
  });
}

/** 可賣的列表：素材與消耗品依數量，裝備只列在背包裡的（穿著的要先卸下）。 */
export function sellRows(c: Character): ShopRow[] {
  const stacks = c.items
    .filter((i) => i.sell_price > 0)
    .map((i) => ({
      key: i.id,
      text: `${i.name} ×${i.quantity}・每個 ${i.sell_price} 晶幣`,
      actions: i.quantity > 1 ? [{ label: "賣 1", quantity: 1 }, { label: "賣全部", quantity: i.quantity }] : [{ label: "賣 1", quantity: 1 }],
    }));
  const gear = c.equipment
    .filter((e) => e.slot === "" && e.sell_price > 0)
    .map((e) => ({
      key: String(e.id),
      equipmentId: e.id,
      text: `${equipmentLabel(e)}・${e.sell_price} 晶幣`,
      actions: [{ label: "賣出", quantity: 1 }],
    }));
  return [...stacks, ...gear];
}
