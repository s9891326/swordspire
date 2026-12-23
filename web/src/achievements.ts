// 成就與稱號（WLD-08）的 API 與顯示文字：不碰 DOM，供單元測試。是否解鎖一律由伺服器判定。
import { post } from "./character.ts";
import { num } from "./format.ts";
import type { Achievement, Achievements, Character } from "./protocol.ts";
import { request } from "./transport.ts";
import { unreachable } from "./edition.ts";

export async function fetchAchievements(): Promise<Achievements> {
  const response = await request("/api/achievements");
  const body = (await response.json().catch(() => ({}))) as Partial<Achievements> & { message?: string };
  if (!response.ok || !body.achievements) throw new Error(body.message ?? unreachable);
  return body as Achievements;
}

/** 掛上某項成就的稱號；空字串代表取下。 */
export function setTitle(achievementId: string): Promise<Character> {
  return post("/api/character/title", { achievement_id: achievementId });
}

/** 名稱前加上稱號，例如「【弒王者】艾琳」。 */
export function titled(name: string, title: string | undefined): string {
  return title ? `【${title}】${name}` : name;
}

export interface AchievementRow {
  key: string;
  title: string;
  details: string[];
  /** 可按的按鈕：掛上或取下；未解鎖時沒有。 */
  action: { label: string; value: string } | null;
}

export function achievementRow(a: Achievement, selected: string): AchievementRow {
  const worn = a.unlocked && a.id === selected;
  return {
    key: a.id,
    title: `${a.name}${worn ? "（使用中）" : a.unlocked ? "（已解鎖）" : ""}`,
    details: [a.description, a.unlocked ? `稱號：${a.title}` : `稱號：${a.title}・進度 ${num(a.progress)}/${num(a.count)}`],
    action: !a.unlocked ? null : worn ? { label: "取下稱號", value: "" } : { label: "掛上稱號", value: a.id },
  };
}

/** 已解鎖的排在前面，各自維持伺服器的順序。 */
export function achievementRows(data: Achievements): AchievementRow[] {
  return [...data.achievements]
    .sort((a, b) => Number(b.unlocked) - Number(a.unlocked))
    .map((a) => achievementRow(a, data.selected));
}

/** 解鎖數，例如「已解鎖 3/13」。 */
export function unlockedSummary(data: Achievements): string {
  return `已解鎖 ${data.achievements.filter((a) => a.unlocked).length}/${data.achievements.length}`;
}
