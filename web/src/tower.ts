// 塔的層與關（WLD-11）。伺服器以全塔序號表示一關，這裡換算成畫面文字：不碰 DOM，供單元測試。
import type { Catalog, StagePreview } from "./protocol.ts";

let tower: Catalog["tower"] = { layers: 2, stages_per_layer: 100, boss_every: 10 };

/** 套用伺服器給的塔結構。 */
export function setTower(next: Catalog["tower"]): void {
  tower = next;
}

/** 限時活動挑戰在「起始關」位置上的代號，與 internal/content 的 EventFloor 相同。 */
export const EVENT_FLOOR = -1;
const eventName = "限時活動挑戰";

/** 隊伍目的地的說明：起始關，或限時活動挑戰。 */
export function destination(n: number): string {
  return n === EVENT_FLOOR ? eventName : `起始${stageName(n)}`;
}

/** 第 n 關（全塔序號，從 1 起算）的名稱。 */
export function stageName(n: number): string {
  if (n === EVENT_FLOOR) return eventName;
  const layer = Math.floor((n - 1) / tower.stages_per_layer) + 1;
  return `第 ${layer} 層第 ${((n - 1) % tower.stages_per_layer) + 1} 關`;
}

/** 目前進度：層、層內關數、每層關數與總層數。 */
export function progressName(n: number): string {
  if (n === EVENT_FLOOR) return eventName;
  const layer = Math.floor((n - 1) / tower.stages_per_layer) + 1;
  const stage = ((n - 1) % tower.stages_per_layer) + 1;
  return `第 ${layer} 層 第 ${stage}／${tower.stages_per_layer} 關（共 ${tower.layers} 層）`;
}

const typeNames = { slash: "斬擊", pierce: "突刺", blunt: "打擊" };

/** 一關的敵人說明：第一行是標題與是否 BOSS，之後一種敵人一行。 */
export function previewLines(title: string, preview: StagePreview): string[] {
  return [
    `${title}：${stageName(preview.floor)}${preview.boss ? "【BOSS】" : ""}`,
    ...preview.monsters.map((m) => {
      const name = m.count > 1 ? `${m.name} ×${m.count}` : m.name;
      const weak = m.weaknesses.map((w) => typeNames[w]).join("、") || "無";
      return `${name}｜弱點：${weak}｜可能掉落：${m.drops.join("、") || "無"}`;
    }),
  ];
}

/** 出發畫面的內容：出發關的進度與敵人；剛開放新的層時另外提示並顯示該層第 1 關。 */
export function departLines(stages: StagePreview[], floor: number, newLayer: number, event?: StagePreview): string[] {
  if (floor === EVENT_FLOOR) return event ? previewLines("挑戰目標", event) : ["限時活動目前沒有開放，請改選起始關。"];
  const find = (n: number) => stages.find((s) => s.floor === n);
  const start = find(floor);
  const lines = [progressName(floor), ...(start ? previewLines("出發關", start) : [])];
  const opened = newLayer !== floor ? find(newLayer) : undefined;
  if (opened) lines.push("新的一層開放了！在出發分頁選擇起始關即可前往。", ...previewLines("新的一層", opened));
  return lines;
}

/** 塔裡所有可能當起始關的全塔序號：各層的第 1、11、21……關。 */
export function allStartStages(): number[] {
  const perLayer = Math.ceil(tower.stages_per_layer / tower.boss_every);
  return Array.from(
    { length: tower.layers * perLayer },
    (_, i) => Math.floor(i / perLayer) * tower.stages_per_layer + (i % perLayer) * tower.boss_every + 1,
  );
}

/** 全塔序號所在的層，從 1 起算。 */
export function layerOf(n: number): number {
  return Math.floor((n - 1) / tower.stages_per_layer) + 1;
}

/** 某一層已解鎖的起始關（全塔序號）；starts 是角色可選的所有起始關。 */
export function layerStarts(starts: number[], layer: number): number[] {
  return starts.filter((n) => layerOf(n) === layer);
}

/** 這一層是否已開放：至少有一個可選的起始關。 */
export function layerOpen(starts: number[], layer: number): boolean {
  return layerStarts(starts, layer).length > 0;
}
