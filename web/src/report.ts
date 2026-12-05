// 戰報顯示規則：重點篩選、關卡分隔與傷害數字。只看伺服器的結構化標記，不比對文字。
import type { Line, LineTag } from "./protocol.ts";

export type LogFilter = "all" | "key";

/** 「重點」列出的標記。 */
const KEY_TAGS: ReadonlySet<LineTag> = new Set<LineTag>([
  "telegraph",
  "parry",
  "dodge",
  "interrupt",
  "broken",
  "switch",
  "critical",
  "defeated",
  "revived",
  "phase",
  "enrage",
  "clear",
  "wipe",
]);

/** 開始新的一關的行，顯示成分隔標題，兩種篩選都保留。 */
export function isDivider(line: Line): boolean {
  return line.tags?.includes("stage") ?? false;
}

/** 目前這一關從哪一行開始（最後一個分隔標題的序號）；還沒有分隔標題時是 0。 */
export function stageStart(lines: Line[]): number {
  return lines.findLast(isDivider)?.seq ?? 0;
}

/** 清除之後仍要顯示的行。 */
export function linesFrom(lines: Line[], from: number): Line[] {
  return lines.filter((line) => line.seq >= from);
}

export function isKey(line: Line): boolean {
  return line.tags?.some((tag) => KEY_TAGS.has(tag)) ?? false;
}

/** 戰報行的樣式類別。 */
export function lineClass(line: Line): string {
  const names = ["line", line.category, ...(line.tags ?? []).map((tag) => `tag-${tag}`)];
  if (isDivider(line)) names.push("divider");
  else if (isKey(line)) names.push("key");
  return names.join(" ");
}

export interface Segment {
  text: string;
  damage: boolean;
}

/** 把文字切出傷害數字；位置以字串索引（UTF-16 碼元）表示。 */
export function segments(line: Line): Segment[] {
  const at = line.damage_at ?? 0;
  const end = at + (line.damage_len ?? 0);
  if (end === at || end > line.text.length) return [{ text: line.text, damage: false }];
  return [
    { text: line.text.slice(0, at), damage: false },
    { text: line.text.slice(at, end), damage: true },
    { text: line.text.slice(end), damage: false },
  ].filter((s) => s.text !== "");
}
