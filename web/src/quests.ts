// 任務 API 與顯示文字：不碰 DOM，供單元測試。進度與可否領獎一律由伺服器判定。
import { num } from "./format.ts";
import { post } from "./character.ts";
import type { Character, Quest } from "./protocol.ts";
import { request } from "./transport.ts";
import { unreachable } from "./edition.ts";

export async function fetchQuests(): Promise<Quest[]> {
  const response = await request("/api/quests");
  const body = (await response.json().catch(() => ({}))) as { quests?: Quest[]; message?: string };
  if (!response.ok || !body.quests) throw new Error(body.message ?? unreachable);
  return body.quests;
}

export function claimQuest(questId: string): Promise<Character> {
  return post("/api/quests/claim", { quest_id: questId });
}

const categories: Record<Quest["category"], string> = { guide: "引導", hunt: "討伐", gather: "蒐集", craft: "製作" };

const verbs: Record<Quest["goal"]["type"], string> = {
  kill: "擊倒",
  floor: "通過關卡",
  allocate: "分配屬性點",
  craft: "製作",
  deliver: "繳交",
};

/** 目標與進度，例如「擊倒灰脊狼 3/10」。 */
export function goalText(goal: Quest["goal"]): string {
  return `${verbs[goal.type]}${goal.target} ${goal.progress}/${goal.count}`;
}

export function rewardText(reward: Quest["reward"]): string {
  const parts = [
    ...(reward.exp ? [`經驗 ${num(reward.exp)}`] : []),
    ...(reward.coins ? [`晶幣 ${num(reward.coins)}`] : []),
    ...reward.items.map((s) => `${s.item.name} ×${s.quantity}`),
  ];
  return `獎勵：${parts.join("・")}`;
}

export interface QuestRow {
  key: string;
  title: string;
  description: string;
  detail: string;
  /** 目標達成、可以領獎。 */
  ready: boolean;
  done: boolean;
}

export function questRow(q: Quest): QuestRow {
  const done = q.state === "done";
  return {
    key: q.id,
    title: `【${categories[q.category]}】${q.name}${done ? "（已完成）" : ""}`,
    description: q.description,
    detail: done ? rewardText(q.reward) : `${goalText(q.goal)}・${rewardText(q.reward)}`,
    ready: q.state === "ready",
    done,
  };
}

/** 任務分區：未解鎖的不顯示；pending 是進行中與可領獎（可領獎在前），done 是已領獎。 */
export function questSections(quests: Quest[]): { pending: QuestRow[]; done: QuestRow[] } {
  const rows = quests.filter((q) => q.state !== "locked").map(questRow);
  return {
    pending: rows.filter((r) => !r.done).sort((a, b) => Number(b.ready) - Number(a.ready)),
    done: rows.filter((r) => r.done),
  };
}

/** 目前的新手引導步驟；全部完成時是 null。 */
export function currentGuide(quests: Quest[]): QuestRow | null {
  const next = quests.find((q) => q.category === "guide" && (q.state === "active" || q.state === "ready"));
  return next ? questRow(next) : null;
}

/** 新手引導收合時的摘要，例如「新手引導：初次狩獵 擊倒灰脊狼 3/10」；全部完成時是空字串。 */
export function guideSummary(quests: Quest[]): string {
  const next = quests.find((q) => q.category === "guide" && (q.state === "active" || q.state === "ready"));
  if (!next) return "";
  return `新手引導：${next.name} ${next.state === "ready" ? "可領獎" : `${next.goal.progress}/${next.goal.count}`}`;
}

/** 玩家沒切換過時引導是否展開：完成第一個引導任務前展開，之後收合。 */
export function guideOpenByDefault(quests: Quest[]): boolean {
  return !quests.some((q) => q.category === "guide" && q.state === "done");
}
