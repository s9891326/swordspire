---
name: next
description: SwordSpire 一氣呵成開發流程：依 docs/roadmap.md 找下一項 → 開 issue、加看板、回填 roadmap → 寫程式與檢查 → 發 PR → CI 通過後自動合併。使用時機：使用者只說「下一個」、「下」或輸入 /next。「開 T0X」「做」「開 PR」「收尾」「改需求」不使用本 skill。
---

# 下一個：從 roadmap 到合併

使用者說「下一個」即代表同意本流程的 commit、push、開 PR，以及 CI 通過後合併，中途不用再問，也不用請使用者看 PR。本 skill 對這些步驟的授權與停止點，優先於 `CLAUDE.md` 指令對照表。

其他規則（架構、程式、完成定義、省用量、commit 格式、看板 ID）一律照 `CLAUDE.md`。

一次只做一項。

## 1. 同步與收尾前一項

```bash
git status --short
gh pr list --state open --json number,title,headRefName,isDraft
```

- 已追蹤檔案有未提交的變更：停下來問，不要 stash、丟棄或混進這次的 commit。例外：目前在本項目的分支、變更屬於本項目，就接續做。
- 有未合併的 PR：不開始下一項。回報該 PR 狀態；CI 失敗就修它（見第 5 節）。

接著 `git switch main && git pull --ff-only`。

用 `GITHUB_TOKEN` 合併不一定會觸發 `Closes #N`，所以檢查 roadmap 上已標 ✅ 但仍開啟的 issue：確認對應 PR 已合併後，`gh issue close <N>`，看板設 Done。

## 2. 找下一項、開 issue

1. 在 `docs/roadmap.md` 找第一個 Issue 欄沒有 ✅ 的列。P2 需求略過。相依項目未完成就停下來說明。
2. 用該列的需求編號搜尋 `docs/requirements/`，只讀相關段落。
3. Issue 欄已有編號就沿用該 issue；否則依 `.github/ISSUE_TEMPLATE/feature.md` 開 issue（標題 `[T0X] …`，標籤 `enhancement`），驗收條件要可驗證。
4. 加入看板，狀態直接設 In Progress。
5. 從 `main` 開分支 `feat/<issue編號>-<簡述>`。

## 3. 實作與檢查

- 只做 issue 範圍內的事。
- 完成到符合 `CLAUDE.md` 的「完成定義」，驗收條件逐項確認。
- 行為與需求不同時，同一次修改更新需求文件。

## 4. 發 PR

1. roadmap 該列回填 `[#N](issue網址) ✅`。
2. 看一遍 diff：沒有除錯殘留、範圍外變更、`.env` 或 token。
3. 只 `git add` 本項目的檔案，commit、push。
4. `gh pr create --base main`，內文含 `Closes #N`、改動摘要、逐項驗收結果。

## 5. CI 與合併

- 合併由 `.github/workflows/ci.yml` 在所有檢查通過後自動 squash 合併並刪分支。所有檢查通過而 PR 仍未合併時，可以自行執行 `gh pr merge --squash --delete-branch`；檢查未跑完或失敗時不可合併。
- 在 App 綁定 PR 並開啟 Auto-fix。不要輪詢 CI。
- CI 失敗：修正、本機重跑檢查、push。
- 收到合併完成的通知時：關閉仍開啟的 issue、看板設 Done、切回 `main` 並 pull。沒收到就留給下次的第 1 步。

## 停下來問使用者

遇到以下情況，不要讓 PR 被合併（尚未開 PR 就不開，已開則 `gh pr ready --undo` 轉 draft），說明原因：

- 驗收條件做不到或無法驗證
- 需要未核准的第三方套件
- 需求矛盾，或有需要使用者決定的設計（遊戲規劃、規則與數值依 `CLAUDE.md` 自行定義，不停下來）
- CI 修了 3 次仍失敗
- `ci.yml` 不存在，或沒有自動合併的 job

不可用刪測試、跳過檢查、放寬 CI 的方式讓它通過。

## 回報

改了什麼、檢查結果、PR 連結、合併狀態、未完成事項。然後停止，提醒使用者 `/clear`，不自動開始下一項。
