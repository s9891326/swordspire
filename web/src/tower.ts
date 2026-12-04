// 塔的層與關（WLD-11）。伺服器以全塔序號表示一關，這裡換算成畫面文字：不碰 DOM，供單元測試。
import type { Catalog } from "./protocol.ts";

let tower: Catalog["tower"] = { layers: 2, stages_per_layer: 100, boss_every: 10 };

/** 套用伺服器給的塔結構。 */
export function setTower(next: Catalog["tower"]): void {
  tower = next;
}

/** 第 n 關（全塔序號，從 1 起算）的名稱。 */
export function stageName(n: number): string {
  const layer = Math.floor((n - 1) / tower.stages_per_layer) + 1;
  return `第 ${layer} 層第 ${((n - 1) % tower.stages_per_layer) + 1} 關`;
}

/** 塔裡所有可能當起始關的全塔序號：各層的第 1、11、21……關。 */
export function allStartStages(): number[] {
  const perLayer = Math.ceil(tower.stages_per_layer / tower.boss_every);
  return Array.from(
    { length: tower.layers * perLayer },
    (_, i) => Math.floor(i / perLayer) * tower.stages_per_layer + (i % perLayer) * tower.boss_every + 1,
  );
}
