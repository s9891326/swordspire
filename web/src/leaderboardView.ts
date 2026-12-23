// 城鎮的「排行」分頁（WLD-16）：每一列是一個角色的最佳一趟，滑鼠移上、聚焦或點一下顯示那一趟的明細。
import { byId, card, fillCards, make } from "./dom.ts";
import { fetchLeaderboard, firstClearDetail, rankCells, rankDetail } from "./leaderboard.ts";
import type { Notify } from "./notice.ts";
import type { RankEntry } from "./protocol.ts";
import { placeTip } from "./tooltip.ts";
import { STATIC } from "./edition.ts";

export interface LeaderboardPanel {
  /** 重新讀取排行。 */
  refresh(): void;
  /** 登出時清掉內容。 */
  clear(): void;
}

function hideTips(): void {
  for (const tip of document.querySelectorAll<HTMLElement>(".rank-tip:not([hidden])")) tip.hidden = true;
}

function position(anchor: HTMLElement, tip: HTMLElement): void {
  const view = document.documentElement;
  const at = placeTip(
    anchor.getBoundingClientRect(),
    { width: tip.offsetWidth, height: tip.offsetHeight },
    { width: view.clientWidth, height: view.clientHeight },
  );
  tip.style.left = `${at.left}px`;
  tip.style.top = `${at.top}px`;
}

function row(e: RankEntry): HTMLElement {
  const item = make("li", e.self ? "rank-self" : "");
  const button = document.createElement("button");
  button.type = "button";
  button.className = "rank-row";
  const [rank, name, level, floor, size] = rankCells(e);
  button.append(
    make("span", "rank-no", rank),
    make("span", "rank-name", e.self ? `${name}（你）` : name),
    make("span", "rank-level", level),
    make("span", "rank-floor", floor),
    make("span", "rank-size", size),
  );

  const detail = rankDetail(e);
  const tip = make("div", "rank-tip");
  tip.id = `rank-tip-${e.rank}`;
  tip.setAttribute("role", "tooltip");
  tip.hidden = true;
  tip.append(make("strong", "", detail.title), ...detail.lines.map((line) => make("span", "", line)));
  button.setAttribute("aria-describedby", tip.id);

  const show = () => {
    hideTips();
    tip.hidden = false;
    position(button, tip);
  };
  const hide = () => {
    tip.hidden = true;
  };
  // 觸控放開時也會送出 pointerleave，只讓滑鼠與筆靠移入移出開關。
  button.addEventListener("pointerenter", (event) => {
    if (event.pointerType !== "touch") show();
  });
  button.addEventListener("pointerleave", (event) => {
    if (event.pointerType !== "touch") hide();
  });
  button.addEventListener("focus", show);
  button.addEventListener("blur", hide);
  button.addEventListener("click", show);
  item.append(button, tip);
  return item;
}

/** 綁定排行分頁，只需呼叫一次。 */
export function bindLeaderboard(notify: Notify): LeaderboardPanel {
  const list = byId("rank-list");
  const status = byId("rank-status");
  /** 只採用最後送出的請求結果。 */
  let latest = 0;

  document.addEventListener("click", (event) => {
    if (!(event.target as Element).closest(".rank-row")) hideTips();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") hideTips();
  });
  const follow = () => {
    for (const tip of document.querySelectorAll<HTMLElement>(".rank-tip:not([hidden])")) {
      const anchor = tip.previousElementSibling;
      if (anchor instanceof HTMLElement) position(anchor, tip);
    }
  };
  document.addEventListener("scroll", follow, { capture: true, passive: true });
  window.addEventListener("resize", follow);

  return {
    refresh() {
      const id = ++latest;
      if (list.childElementCount === 0) status.textContent = "讀取中…";
      fetchLeaderboard().then(
        (board) => {
          if (id !== latest) return;
          status.textContent = board.entries.length > 0 ? "" : STATIC ? "還沒有通過任何一關，出發爬塔吧！" : "還沒有人通過任何一關，出發爬塔搶第一吧！";
          list.replaceChildren(...board.entries.map(row));
          const cards = (board.first_clears ?? []).map((f) => {
            const detail = firstClearDetail(f);
            return card(detail.title, detail.lines);
          });
          fillCards("first-clear-list", cards, STATIC ? "還沒有打倒任何樓層 BOSS。" : "還沒有人打倒任何樓層 BOSS。");
        },
        (error: unknown) => {
          if (id !== latest) return;
          status.textContent = "";
          notify(error instanceof Error ? `讀取排行失敗：${error.message}` : "讀取排行失敗");
        },
      );
    },
    clear() {
      latest++;
      list.replaceChildren();
      byId("first-clear-list").replaceChildren();
      status.textContent = "";
    },
  };
}
