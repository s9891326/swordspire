// 背包圖示（UI-13）：自製的內嵌 SVG 線稿，畫布 24×24。顏色由樣式的 tone 類別決定，沿用主題色。
import type { Character } from "./protocol.ts";

export type Tone = "accent" | "ally" | "enemy" | "system" | "plain" | "life";

export interface Icon {
  /** SVG path 的 d。 */
  path: string;
  tone: Tone;
}

const shapes = {
  fang: "M6 3c6 0 12 2 12 6-1 6-4 10-9 12 3-5 3-9 1-12-1-2-2-4-4-6Z",
  pelt: "M7 3l5 3 5-3 3 5-3 3 2 7-4 3-3-3-3 3-4-3 2-7-3-3Z",
  husk: "M12 3c6 3 8 9 5 15l-5 3-5-3C4 12 6 6 12 3Zm0 0v18",
  sheath: "M16 3l5 5-11 11-5 2 2-5Zm-3 3 5 5M10 9l5 5",
  axe: "M5 20 15 8M11 4c5-2 10 3 8 8-3-1-5-1-6 1l-4-4c2-1 2-3 2-5Z",
  core: "M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16Zm0 4a4 4 0 1 1 0 8 4 4 0 0 1 0-8Z",
  meat: "M14 4c5 0 7 5 5 9s-7 5-10 3l-3 3a2 2 0 1 1-2-2 2 2 0 1 1-1-3l5-1c-2-4 1-9 6-9Z",
  crystal: "M12 2l6 7-6 13-6-13Zm-6 7h12M12 2 9 9l3 13 3-13Z",
  scale: "M4 5h16c0 8-3 13-8 16C7 18 4 13 4 5Zm4 4c1 4 7 4 8 0",
  wing: "M3 6c8-3 15 0 18 8l-5-2-2 5-3-4-4 4V11Z",
  plate: "M5 4l14 1-2 7 3 6-9 3-7-4 3-6Zm4 5h1m4 6h1",
  mandible: "M5 21c-3-9 3-17 15-18-6 4-9 8-9 12l-3-1 1 4Z",
  spike: "M4 20 13 11M20 4l-3 11-3-5-5-3Z",
  sac: "M9 3h6l-1 4c4 2 6 5 5 9-1 3-4 5-7 5s-6-2-7-5c-1-4 1-7 5-9Zm0 11h1m4 3h1",
  flame: "M12 2c1 5 7 7 7 13a7 7 0 0 1-14 0c0-3 2-5 3-6 0 2 1 3 2 3 1-4 0-7 2-10Z",
  shard: "M10 3l9 6-4 12-10-5Zm0 0 1 9 4 9m-4-9 8-3",
  horn: "M4 20c0-9 5-16 16-17-4 3-5 6-5 9 0 5-5 8-11 8Zm4-6 4 3",
  arm: "M6 21V11c0-2 2-2 3-1V5c0-2 3-2 3 0V4c0-2 3-2 3 0v2c0-2 3-2 3 0v9l-3 6Z",
  potion: "M9 3h6M10 3v5l-4 7c-1 3 1 6 4 6h4c3 0 5-3 4-6l-4-7V3M7 15h10",
  revive: "M12 2l5 6-5 14L7 8Zm0 6v7m-3-4h6",
  vial: "M8 3h8M9 3v15a3 3 0 0 0 6 0V3M9 12h6",
  jar: "M7 4h10v3H7Zm-1 3h12v11a3 3 0 0 1-3 3H9a3 3 0 0 1-3-3Zm3 7h6",
  pouch: "M9 4h6l-2 4h-2Zm2 4c-4 2-7 6-6 10 1 2 3 3 7 3s6-1 7-3c1-4-2-8-6-10",
  bottle: "M10 3h4v5l3 3v8a2 2 0 0 1-2 2H9a2 2 0 0 1-2-2v-8l3-3Z",
};

const icon = (shape: keyof typeof shapes, tone: Tone): Icon => ({ path: shapes[shape], tone });

const byItem: Record<string, Icon> = {
  wolf_fang: icon("fang", "plain"),
  wolf_pelt: icon("pelt", "plain"),
  beetle_shell: icon("husk", "life"),
  boar_tusk: icon("horn", "plain"),
  king_fang: icon("shard", "enemy"),
  king_claw: icon("sheath", "enemy"),
  king_tusk: icon("axe", "enemy"),
  king_heart: icon("core", "enemy"),
  amber_rabbit_meat: icon("meat", "accent"),
  frost_oath_crystal: icon("crystal", "ally"),
  marsh_scale: icon("scale", "life"),
  mist_membrane: icon("wing", "system"),
  rust_plate: icon("plate", "accent"),
  queen_carapace: icon("husk", "system"),
  queen_mandible: icon("mandible", "system"),
  queen_tail: icon("spike", "system"),
  queen_venom_sac: icon("sac", "life"),
  ember_gland: icon("flame", "enemy"),
  obsidian_shard: icon("shard", "system"),
  ash_pelt: icon("pelt", "enemy"),
  colossus_core: icon("core", "system"),
  colossus_crown: icon("horn", "accent"),
  colossus_arm: icon("arm", "accent"),
  colossus_ember: icon("flame", "ally"),
  gale_feather: icon("wing", "ally"),
  thunder_pelt: icon("pelt", "accent"),
  sky_crystal: icon("crystal", "system"),
  bell_bronze: icon("plate", "plain"),
  drake_heartscale: icon("scale", "ally"),
  drake_membrane: icon("wing", "enemy"),
  drake_horn: icon("horn", "ally"),
  drake_eye: icon("core", "life"),
  duelist_steel: icon("sheath", "ally"),
  duelist_mask: icon("husk", "plain"),
  duelist_blade: icon("sheath", "accent"),
  duelist_oath: icon("shard", "life"),
  healing_potion: icon("potion", "enemy"),
  revive_crystal: icon("revive", "accent"),
  antidote: icon("vial", "life"),
  loosening_salve: icon("jar", "ally"),
};

const byKind = { material: icon("pouch", "plain"), consumable: icon("bottle", "ally") };

/** 道具的圖示；沒有專屬圖示的用類別預設圖示。 */
export function itemIcon(id: string, kind: Character["items"][number]["kind"]): Icon {
  return (Object.hasOwn(byItem, id) ? byItem[id] : undefined) ?? byKind[kind] ?? byKind.material;
}
