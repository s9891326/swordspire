// 靜態版的好友分頁：自己的好友碼、分享連結，以及從分享連結開啟時帶入對方的好友碼（WEB-08）。
import { notify } from "../app.ts";
import { byId, make } from "../dom.ts";
import { fetchFriends } from "../friends.ts";
import { friendLink, sharedCode } from "./friendCode.ts";

function copyButton(label: string, text: () => string): HTMLButtonElement {
  const b = make("button", "", label) as HTMLButtonElement;
  b.type = "button";
  b.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(text());
      notify("已複製。", "success");
    } catch {
      notify("無法自動複製，請自行選取好友碼複製。");
    }
  });
  return b;
}

/** 需在核心可以使用之後呼叫。 */
export async function showFriendCode(): Promise<void> {
  const code = (await fetchFriends()).code ?? "";
  const own = make("section", "friend-code");
  const field = document.createElement("input");
  field.readOnly = true;
  field.value = code;
  field.addEventListener("focus", () => field.select());
  const label = make("label", "", "你的好友碼 ");
  label.append(field);
  own.append(
    label,
    copyButton("複製好友碼", () => code),
    copyButton("複製分享連結", () => friendLink(location.href, code)),
    make("p", "hint", "把好友碼傳給朋友，雙方都加入對方的好友碼後才成為好友。好友碼可以公開。"),
  );
  byId("friend-form").before(own);
}

/** 從分享連結開啟時填入對方的好友碼並切到好友分頁；由玩家自己按下加入。 */
export function acceptSharedCode(): void {
  const code = sharedCode(location.hash);
  if (!code) return;
  history.replaceState(null, "", location.pathname + location.search);
  byId<HTMLInputElement>("friend-name").value = code;
  byId("tab-town-friends").click();
  // 啟動過程會收掉通知，直接寫在表單旁。
  document.getElementById("friend-shared")?.remove();
  const hint = make("p", "hint", "已帶入朋友的好友碼，按「加入好友」完成。");
  hint.id = "friend-shared";
  hint.setAttribute("role", "status");
  byId("friend-form").after(hint);
  byId("friend-form").addEventListener("submit", () => hint.remove(), { once: true });
}
