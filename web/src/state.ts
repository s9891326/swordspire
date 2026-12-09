// 畫面狀態與顯示規則：不碰 DOM 與網路，供單元測試。
import { num } from "./format.ts";
import type { Fighter, Intermission, Part, ServerMessage, Snapshot, WeaponView } from "./protocol.ts";

export const PLAYER_TEAM = "players";
export const DEFAULT_STYLE = "mixed";

export type Battle = Omit<Snapshot, "styles"> & {
  /** 整備點的收穫；不在整備點時為 null。 */
  rest: Intermission | null;
};

/** 套用一則伺服器訊息，回傳新的戰鬥狀態；沒有戰鬥時忽略 battle.events 與 run.intermission。 */
export function applyMessage(battle: Battle | null, message: ServerMessage): Battle | null {
  switch (message.type) {
    case "battle.snapshot": {
      const { styles: _, ...snapshot } = message.data;
      // 在整備點時，快照之後緊接著是 run.intermission。
      return { ...snapshot, rest: null };
    }
    case "battle.events":
      if (!battle) return null;
      // 整備點中的更新（喝藥、改模式）保留整備點的內容。
      return {
        ...battle,
        ...message.data,
        rest: message.data.phase === "rest" ? battle.rest : null,
        lines: battle.lines.concat(message.data.lines),
      };
    case "run.intermission":
      return battle ? { ...battle, rest: message.data } : null;
    default:
      return battle;
  }
}

/**
 * 參戰者卡片要顯示的內容。一關打完後不顯示行動狀態，只保留倒地；
 * 整趟結束時角色已回城，我方顯示回滿的 HP / SP。
 */
export function cardFighters(battle: Battle): Fighter[] {
  if (!battle.ended && battle.phase !== "rest") return battle.fighters;
  return battle.fighters.map(({ action: _, statuses: __, ...f }) => {
    // 整備點上 HP 大於 0 的角色已經起身。
    const down = f.phase === "defeated" && (battle.ended || f.hp <= 0);
    const home = battle.ended && f.team === PLAYER_TEAM;
    return { ...f, phase: down ? f.phase : "", hp: home ? f.max_hp : f.hp, sp: home ? f.max_sp : f.sp };
  });
}

/** 整備點還要等多少毫秒隊長才能按繼續，最小為 0；本地時間只供畫面參考，實際以伺服器為準。 */
export function continueDelayMs(rest: Intermission, anchor: Anchor, now: number, tickMs: number): number {
  return Math.max(0, (rest.continue_at - anchor.tick) * tickMs - (now - anchor.at));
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
  if (battle.ended || battle.phase === "rest") return [];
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
  stunned: "暈眩",
  defeated: "倒地",
};

const modeNames: Record<string, string> = {
  attack: "自動戰鬥",
  defend: "自動守備",
};

export function phaseName(phase: string): string {
  return phaseNames[phase] ?? phase;
}

export function modeName(mode: string): string {
  return modeNames[mode] ?? mode;
}

/** 狀態列文字：階段，進行中的攻擊另附招式名稱；有狀態異常時附在最後。 */
export function statusText(f: Fighter): string {
  const text = f.action ? `${phaseName(f.phase)}・${f.action.name}` : phaseName(f.phase);
  return f.statuses?.length ? `${text}｜${f.statuses.join("、")}` : text;
}

/** 部位列文字：未破壞顯示剩餘耐久，破壞後標示已破壞。 */
export function partText(p: Part): string {
  return p.broken ? `${p.name}：已破壞` : `${p.name}：${num(p.hp)}/${num(p.max_hp)}`;
}

/** 玩家卡的武器行：名稱與耐久，低耐久加警告，碎裂後是徒手；沒有耐久資料時為空字串。 */
export function weaponText(f: Fighter): string {
  const w = f.weapon;
  if (!w) return "";
  if (w.broken) return `${w.name}（武器已碎裂）`;
  return `${weaponName(w)}　耐久 ${num(w.durability)}／${num(w.max_durability)}${w.low ? " ⚠" : ""}`;
}

/** 武器名稱加上種類，例如「鐵製細劍（細劍）」；沒有種類或與名稱相同時只有名稱。 */
export function weaponName(w: WeaponView): string {
  return w.kind && w.kind !== w.name ? `${w.name}（${w.kind}）` : w.name;
}

export function percent(value: number, max: number): number {
  return max > 0 ? Math.min(100, Math.max(0, (value / max) * 100)) : 0;
}

/** 敵人卡的鎖定對象與出招中的招式；沒有進行中的攻擊時為空字串。 */
export function lockText(f: Fighter, fighters: Fighter[]): string {
  if (!f.action) return "";
  const target = f.action.target_id;
  return `鎖定 ${target ? fighterName(target, fighters) : "全體"}｜${f.action.name}`;
}

/** 敵人卡的最近行動與結果；還沒出手時為空字串。 */
export function strikeText(f: Fighter, fighters: Fighter[]): string {
  const s = f.strike;
  if (!s) return "";
  const target = s.target_id ? fighterName(s.target_id, fighters) : "多名目標";
  const result = { hit: `${num(s.damage)} 傷害`, parried: "被招架", dodged: "被迴避" }[s.outcome];
  return `最近 ${s.name} → ${target}：${result}`;
}

function fighterName(id: string, fighters: Fighter[]): string {
  return fighters.find((f) => f.id === id)?.name ?? id;
}

/** 戰鬥頂部的出沒怪物：同名的合併計數；沒有敵人時為空字串。 */
export function monstersText(fighters: Fighter[]): string {
  const counts = new Map<string, number>();
  for (const f of fighters) {
    if (f.team !== PLAYER_TEAM) counts.set(f.name, (counts.get(f.name) ?? 0) + 1);
  }
  const names = [...counts].map(([name, n]) => (n > 1 ? `${name} ×${n}` : name));
  return names.length > 0 ? `出沒：${names.join("、")}` : "";
}

const retreatTexts = {
  order: "撤退回城",
  timeout: "關卡超過時限，全隊撤退",
  deserted: "全員離線過久，全隊撤退",
} as const;

/** 這趟結束時的結果標題；還沒結束時是空字串。eventFloor 是限時活動挑戰的關。 */
export function resultText(battle: Pick<Battle, "ended" | "victory" | "retreat" | "floor">, eventFloor: number): string {
  if (!battle.ended) return "";
  if (battle.retreat) return `${retreatTexts[battle.retreat]}……本趟晶幣失去一半，素材全數帶回`;
  if (!battle.victory) return "全滅……回城後 HP / SP 回滿";
  return battle.floor === eventFloor ? "討伐成功！HP / SP 已回滿" : "平安回城！HP / SP 已回滿";
}

/** 隊長（單人出戰是本人）在關卡進行中可以撤退。 */
export function canRetreat(battle: Pick<Battle, "ended" | "phase">, leader: boolean): boolean {
  return leader && !battle.ended && battle.phase === "fight";
}
