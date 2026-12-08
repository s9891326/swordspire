// 參戰者卡片上的浮動效果與破綻倒數；只有資料轉換，畫面在 fighters.ts。
import { num } from "./format.ts";
import type { Effect, EffectKind, Fighter, Line } from "./protocol.ts";
import { type Anchor, secondsLeft } from "./state.ts";

/** 同一張卡片同時顯示的浮動效果上限，較舊的先移除。 */
export const MAX_FLOATERS = 3;

export interface Floater {
  text: string;
  kind: EffectKind;
}

export function floaterOf(e: Effect): Floater {
  const amount = num(e.amount ?? 0);
  switch (e.kind) {
    case "critical":
      return { text: `暴擊 ${amount}`, kind: e.kind };
    case "blocked":
      return { text: `格擋 ${amount}`, kind: e.kind };
    case "heal":
      return { text: `+${amount}`, kind: e.kind };
    case "parry":
      return { text: "招架", kind: e.kind };
    case "dodge":
      return { text: "迴避", kind: e.kind };
    default:
      return { text: amount, kind: e.kind };
  }
}

/** 依參戰者分組這批戰報的效果，每人只留最新的 MAX_FLOATERS 個。 */
export function floatersByTarget(lines: Line[]): Map<string, Floater[]> {
  const out = new Map<string, Floater[]>();
  for (const line of lines) {
    if (!line.effect) continue;
    const list = out.get(line.effect.target_id) ?? [];
    list.push(floaterOf(line.effect));
    out.set(line.effect.target_id, list.slice(-MAX_FLOATERS));
  }
  return out;
}

/** 受到傷害（不含招架、迴避與回復）時卡片要閃爍。 */
export function isHurt(f: Floater): boolean {
  return f.kind === "damage" || f.kind === "critical" || f.kind === "blocked";
}

/** 破綻與暈眩的倒數文字；其他階段或沒有結束 tick 時為空字串。 */
export function stunText(f: Pick<Fighter, "phase" | "phase_end">, anchor: Anchor, now: number, tickMs: number): string {
  if (!f.phase_end || (f.phase !== "broken" && f.phase !== "stunned")) return "";
  return `${secondsLeft(f.phase_end, anchor, now, tickMs).toFixed(1)} 秒`;
}
