// 爬塔排行榜（WLD-16）的 API 與顯示文字：不碰 DOM，供單元測試。名次與紀錄由伺服器決定。
import { titled } from "./achievements.ts";
import type { FirstClear, Leaderboard, RankEntry, RankMember } from "./protocol.ts";
import { stageName } from "./tower.ts";
import { request } from "./transport.ts";
import { unreachable } from "./edition.ts";

export async function fetchLeaderboard(): Promise<Leaderboard> {
  const response = await request("/api/leaderboard");
  // 代理或伺服器故障時內文可能不是 JSON。
  const body = (await response.json().catch(() => ({}))) as Partial<Leaderboard> & { message?: string };
  if (!response.ok || !body.entries) throw new Error(body.message ?? unreachable);
  return body as Leaderboard;
}

/** 隊伍人數的說明。 */
export function partySize(n: number): string {
  return n <= 1 ? "單人" : `${n} 人隊伍`;
}

/** 一列的各欄文字：名次、名稱、等級、最高關、隊伍人數。 */
export function rankCells(e: RankEntry): string[] {
  return [`${e.rank}`, titled(e.name, e.title), `等級 ${e.level}`, stageName(e.floor), partySize(e.members.length)];
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

/** 結束時間的日期（本地時間），格式 YYYY/MM/DD；無法解析時為空字串。 */
export function endedDate(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getFullYear()}/${pad(d.getMonth() + 1)}/${pad(d.getDate())}`;
}

/** 這一趟是怎麼結束的。 */
export function outcomeText(e: RankEntry): string {
  return e.wiped ? `在${stageName(e.end_floor)}全滅` : "平安回城";
}

export function memberText(m: RankMember): string {
  const weapon = m.weapon_kind && m.weapon_kind !== m.weapon ? `${m.weapon}（${m.weapon_kind}）` : m.weapon;
  return `${titled(m.name, m.title)}・${weapon}`;
}

/** 滑鼠移上時的明細：標題與各行。 */
export function rankDetail(e: RankEntry): { title: string; lines: string[] } {
  const date = endedDate(e.ended_at);
  return {
    title: `最高通過${stageName(e.floor)}`,
    lines: [
      `從${stageName(e.start_floor)}出發，${outcomeText(e)}${date ? `（${date}）` : ""}`,
      ...e.members.map(memberText),
    ],
  };
}

/** 首殺榜的一張卡片：標題是關卡，內容是日期與隊員（WLD-08）。 */
export function firstClearDetail(f: FirstClear): { title: string; lines: string[] } {
  const date = endedDate(f.cleared_at);
  return {
    title: `${stageName(f.floor)}${f.self ? "（你的隊伍）" : ""}`,
    lines: [`${date ? `${date}・` : ""}${partySize(f.members.length)}`, ...f.members.map(memberText)],
  };
}
