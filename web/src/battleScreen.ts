// 戰鬥畫面：戰場、整備點與戰後結果。
import { app, connected } from "./app.ts";
import { settlementLines, statLines } from "./character.ts";
import { byId, make, reveal } from "./dom.ts";
import { renderFighters, updateStuns } from "./fighters.ts";
import { isLeader } from "./party.ts";
import type { Settlement } from "./protocol.ts";
import { renderRest } from "./restView.ts";
import { canRetreat, cardFighters, continueDelayMs, monstersText, resultText, telegraphs } from "./state.ts";
import type { Battle } from "./state.ts";
import { renderTelegraphs, updateCountdowns } from "./telegraph.ts";
import { EVENT_FLOOR, progressName } from "./tower.ts";

export function showResult(text: string, settlement?: Settlement, stats: string[] = []): void {
  const panel = byId("result");
  const appeared = Boolean(panel.hidden);
  panel.hidden = text === "";
  byId("result-text").textContent = text;
  const lines = settlement ? settlementLines(settlement) : [];
  byId("settlement").replaceChildren(...lines.map((line) => make("li", "", line)));
  byId("stats-title").hidden = stats.length === 0;
  byId("stats").replaceChildren(...stats.map((line) => make("li", "", line)));
  reveal(panel, appeared);
}

export function renderBattle(current: Battle): void {
  byId("floor").textContent = progressName(current.floor);
  byId("stage-monsters").textContent = monstersText(current.fighters);
  renderFighters(cardFighters(current), current.you);
  renderTelegraphs(telegraphs(current));
  tickCountdowns();
  renderRestPoint(current);
  const retreat = byId<HTMLButtonElement>("battle-retreat");
  retreat.hidden = !canRetreat(current, app.party === null || isLeader(app.party));
  retreat.disabled = !connected();
  showResult(resultText(current, EVENT_FLOOR), current.settlement, statLines(current.stats ?? [], current.you));
}

/** 整備點的畫面；繼續鈕在停留時間夠了之後才能按。 */
export function renderRestPoint(current: Battle): void {
  renderRest({
    rest: current.rest,
    me: current.fighters.find((f) => f.id === current.you),
    leader: app.party === null || isLeader(app.party),
    connected: connected(),
    delayMs: current.rest && app.catalog ? continueDelayMs(current.rest, app.anchor, performance.now(), app.catalog.tick_ms) : 0,
    advanceStages: app.catalog?.advance_stages ?? 0,
  });
}

export function tickCountdowns(): void {
  if (app.catalog) {
    updateCountdowns(app.anchor, performance.now(), app.catalog.tick_ms);
    updateStuns(app.anchor, performance.now(), app.catalog.tick_ms);
  }
  if (app.battle?.rest) renderRestPoint(app.battle);
}
