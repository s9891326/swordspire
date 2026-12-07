// 出發分頁的「移動到某一層」：選樓層、看樓層說明、選起始關；單人出戰與找隊伍都以這裡的選擇為準。
import { byId } from "./dom.ts";
import type { Catalog, Character } from "./protocol.ts";
import { layerOf, layerOpen, layerStarts, stageName } from "./tower.ts";

let layer = 0; // 0 代表還沒選過，第一次顯示時移到最高已開放的層
let floor = 1;
let starts: number[] = [1];
let onChange: () => void = () => {};

/** 目前選的起始關（全塔序號）。 */
export function selectedFloor(): number {
  return floor;
}

/** 綁定樓層按鈕與起始關選單，只需呼叫一次；選擇改變時呼叫 changed。 */
export function bindLocation(changed: () => void): void {
  onChange = changed;
  byId("layer-nav").addEventListener("click", (event) => {
    const button = (event.target as HTMLElement).closest<HTMLButtonElement>("button[data-layer]");
    if (!button || button.disabled) return;
    move(Number(button.dataset.layer));
    onChange();
  });
  byId<HTMLSelectElement>("location-floor").addEventListener("change", (event) => {
    floor = Number((event.target as HTMLSelectElement).value);
    onChange();
  });
}

function move(to: number): void {
  layer = to;
  floor = layerStarts(starts, to)[0] ?? 1;
}

export function renderLocation(catalog: Catalog, character: Character | null): void {
  starts = character?.start_floors ?? [1];
  const total = catalog.tower.layers;
  if (layer === 0) move(Math.max(1, ...Array.from({ length: total }, (_, i) => i + 1).filter((l) => layerOpen(starts, l))));
  // 起始關失效（例如換了角色）時回到本層第一個可選的。
  if (!starts.includes(floor) || layerOf(floor) !== layer) move(layerOpen(starts, layer) ? layer : 1);

  byId("layer-nav").replaceChildren(
    ...Array.from({ length: total }, (_, i) => {
      const n = i + 1;
      const open = layerOpen(starts, n);
      const name = catalog.tower.layer_info?.[i]?.name ?? "";
      const button = document.createElement("button");
      button.textContent = `${open ? "" : "🔒 "}第 ${n} 層${name ? `・${name}` : ""}`;
      button.type = "button";
      button.dataset.layer = String(n);
      button.disabled = !open;
      button.setAttribute("aria-pressed", String(n === layer));
      if (!open) button.title = "擊敗上一層的指定 BOSS 後開放";
      return button;
    }),
  );
  const info = catalog.tower.layer_info?.[layer - 1];
  byId("layer-name").textContent = `第 ${layer} 層${info?.name ? `・${info.name}` : ""}`;
  byId("layer-desc").textContent = info?.description ?? "";
  byId("layer-desc").hidden = !info?.description;
  const highest = character?.record.highest_floor ?? 0;
  byId("layer-progress").textContent =
    layerOf(Math.max(highest, 1)) === layer && highest > 0 ? `這一層最高通過${stageName(highest)}` : "這一層還沒有通過紀錄";

  const select = byId<HTMLSelectElement>("location-floor");
  const options = layerStarts(starts, layer);
  // 選單內容沒變就不重建，免得展開中的選單被關掉。
  if ([...select.options].map((o) => o.value).join() !== options.join()) {
    select.replaceChildren(...options.map((n) => new Option(stageName(n), String(n))));
  }
  select.value = String(floor);
}
