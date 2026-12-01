import assert from "node:assert/strict";
import { test } from "node:test";
import { receiveChat } from "../src/chat.ts";

// 只提供顯示聊天用到的 DOM；寫入 innerHTML 會讓測試失敗。
interface Fake {
  children: Fake[];
  textContent: string;
  scrollTop: number;
  scrollHeight: number;
  clientHeight: number;
  innerHTML: string;
  append(...rows: Fake[]): void;
  replaceChildren(...rows: Fake[]): void;
  readonly firstElementChild: { remove(): void } | null;
}

function element(): Fake {
  const children: Fake[] = [];
  return {
    children,
    textContent: "",
    scrollTop: 0,
    scrollHeight: 0,
    clientHeight: 0,
    set innerHTML(_: string) {
      throw new Error("聊天不可解析 HTML");
    },
    append: (...rows) => void children.push(...rows),
    replaceChildren: (...rows) => void children.splice(0, children.length, ...rows),
    get firstElementChild() {
      return children.length > 0 ? { remove: () => void children.shift() } : null;
    },
  };
}

test("聊天內容以純文字顯示，近期訊息取代畫面內容", () => {
  const log = element();
  Object.assign(globalThis, { document: { getElementById: () => log, createElement: element } });
  const say = (seq: number, text: string) => ({ seq, member_id: "p1", name: "甲", text });
  const texts = () => log.children.map((c) => c.textContent);

  receiveChat({ history: false, messages: [say(1, "<img src=x onerror=alert(1)>")] });
  assert.deepEqual(texts(), ["甲：<img src=x onerror=alert(1)>"]);
  receiveChat({ history: false, messages: [say(2, "&amp;")] });
  assert.equal(texts().length, 2);
  receiveChat({ history: true, messages: [say(2, "&amp;")] });
  assert.deepEqual(texts(), ["甲：&amp;"]);
  for (let seq = 3; seq < 150; seq++) receiveChat({ history: false, messages: [say(seq, "嗨")] });
  assert.equal(texts().length, 100);
});
