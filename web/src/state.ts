// 畫面狀態與顯示規則：不碰 DOM 與網路，供單元測試。
import type { Fighter, ServerMessage, Snapshot } from "./protocol.ts";

export const PLAYER_TEAM = "players";
export const DEFAULT_STYLE = "mixed";

export type Battle = Omit<Snapshot, "styles">;

/** 套用一則伺服器訊息，回傳新的戰鬥狀態；沒有戰鬥時忽略 battle.events。 */
export function applyMessage(battle: Battle | null, message: ServerMessage): Battle | null {
  switch (message.type) {
    case "battle.snapshot": {
      const { styles: _, ...snapshot } = message.data;
      return snapshot;
    }
    case "battle.events":
      if (!battle) return null;
      return { ...battle, ...message.data, lines: battle.lines.concat(message.data.lines) };
    default:
      return battle;
  }
}

export interface Telegraph {
  actorId: string;
  actor: string;
  skill: string;
  text: string;
  target: string;
  impactTick: number;
}

/** 進行中的敵方預兆，依判定時間由近到遠排序。 */
export function telegraphs(battle: Battle): Telegraph[] {
  if (battle.ended) return [];
  const names = new Map(battle.fighters.map((f) => [f.id, f.name]));
  const out: Telegraph[] = [];
  for (const f of battle.fighters) {
    const act = f.action;
    if (f.team === PLAYER_TEAM || !act?.telegraph) continue;
    out.push({
      actorId: f.id,
      actor: f.name,
      skill: act.name,
      text: act.telegraph,
      target: act.target_id ? (names.get(act.target_id) ?? act.target_id) : "所有人",
      impactTick: act.impact_tick,
    });
  }
  return out.sort((a, b) => a.impactTick - b.impactTick);
}

/** 最近一次收到的 tick 與收到它的時間（毫秒）。 */
export interface Anchor {
  tick: number;
  at: number;
}

/**
 * 距離 impactTick 的秒數，最小為 0。
 * 沒有變化的 tick 伺服器不送訊息，所以用本地時間推算目前的 tick。
 */
export function secondsLeft(impactTick: number, anchor: Anchor, now: number, tickMs: number): number {
  return Math.max(0, (impactTick - anchor.tick) * tickMs - (now - anchor.at)) / 1000;
}

const phaseNames: Record<string, string> = {
  ready: "待機",
  windup: "蓄勢",
  active: "出招",
  recovery: "收招",
  guard: "架勢",
  broken: "破綻",
  defeated: "倒地",
};

const modeNames: Record<string, string> = {
  attack: "自動戰鬥",
  defend: "自動防禦",
};

export function phaseName(phase: string): string {
  return phaseNames[phase] ?? phase;
}

export function modeName(mode: string): string {
  return modeNames[mode] ?? mode;
}

/** 狀態列文字：階段，進行中的攻擊另附招式名稱。 */
export function statusText(f: Fighter): string {
  return f.action ? `${phaseName(f.phase)}・${f.action.name}` : phaseName(f.phase);
}

export function percent(value: number, max: number): number {
  return max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0;
}
