import assert from "node:assert/strict";
import { test } from "node:test";
import { loadSound, saveSound } from "../src/preference.ts";
import type { ServerMessage } from "../src/protocol.ts";
import { type AudioOutput, battleSound, createPlayer, type SoundEvent, soundLength, soundNotes } from "../src/sound.ts";
import type { Battle } from "../src/state.ts";

const events: SoundEvent[] = ["depart", "fight", "clear", "wipe", "forge", "enhanced", "enhance_failed"];
const styles = ["brief", "mixed", "novel", "live"];

test("每個事件在四種風格都有音效，長度符合上限且音色各不相同", () => {
  for (const event of events) {
    const seen = new Set<string>();
    for (const style of styles) {
      const notes = soundNotes(style, event);
      assert.ok(notes.length > 0, `${style} ${event}`);
      assert.ok(soundLength(notes) <= (style === "brief" ? 0.2 : 1.5), `${style} ${event} 太長`);
      seen.add(JSON.stringify(notes));
    }
    assert.equal(seen.size, styles.length, event);
    assert.equal(soundNotes("brief", event).length, 1);
  }
  assert.deepEqual(soundNotes("不存在", "clear"), soundNotes("mixed", "clear"));
});

test("同一風格的事件彼此分得出來", () => {
  for (const style of styles) {
    assert.equal(new Set(events.map((e) => JSON.stringify(soundNotes(style, e)))).size, events.length, style);
  }
});

function battle(phase: Battle["phase"], extra: Partial<Battle> = {}): Battle {
  return { phase, floor: 1, tick: 10, ended: phase === "over", victory: false, fighters: [], lines: [], style: "mixed", you: "p1", rest: null, ...extra };
}

function update(phase: Battle["phase"], extra: Partial<Battle> = {}): ServerMessage {
  return { type: "battle.events", data: { ...battle(phase), ...extra } };
}

function snapshot(tick: number, phase: Battle["phase"] = "fight"): ServerMessage {
  return { type: "battle.snapshot", data: { ...battle(phase, { tick }), styles: [] } };
}

test("戰鬥音效只在出發與階段變化時播", () => {
  const cases: [string, Battle | null, ServerMessage, SoundEvent | null][] = [
    ["出發", null, snapshot(0), "depart"],
    ["上一趟結束後再出發", battle("over"), snapshot(0), "depart"],
    ["第 0 tick 換風格", battle("fight", { tick: 0 }), snapshot(0), null],
    ["戰鬥中重新連線", null, snapshot(30), null],
    ["整備點重新連線", null, snapshot(30, "rest"), null],
    ["換風格", battle("rest"), snapshot(30, "rest"), null],
    ["開打", battle("rest"), update("fight"), "fight"],
    ["連續推進開打", battle("rest"), update("fight", { advancing: true }), null],
    ["戰鬥中的更新", battle("fight"), update("fight"), null],
    ["過關", battle("fight"), update("rest"), "clear"],
    ["活動勝利", battle("fight"), update("over", { victory: true }), "clear"],
    ["全滅", battle("fight"), update("over"), "wipe"],
    ["整備點的更新", battle("rest"), update("rest"), null],
    ["回城", battle("rest"), update("over", { victory: true }), null],
    ["結束後的更新", battle("over"), update("over"), null],
    ["沒有戰鬥", null, update("rest"), null],
  ];
  for (const [name, before, message, want] of cases) assert.equal(battleSound(before, message), want, name);
});

function fakeOutput(state = "running") {
  const starts: number[] = [];
  const buses: { cut: boolean; volume: number }[] = [];
  const param = () => ({ value: 0, setValueAtTime() {}, linearRampToValueAtTime() {} });
  const output = {
    state,
    currentTime: 0,
    destination: {},
    resumed: 0,
    resume() {
      this.resumed++;
      return Promise.reject(new Error("不允許播放"));
    },
    createGain() {
      const bus = { cut: false, volume: 0 };
      const gain = param();
      return {
        gain,
        connect(to: unknown) {
          if (to !== output.destination) return;
          bus.volume = gain.value;
          buses.push(bus);
        },
        disconnect: () => void (bus.cut = true),
      };
    },
    createOscillator: () => ({ type: "", frequency: param(), connect() {}, start: (at: number) => void starts.push(at), stop() {} }),
  };
  return { output, starts, buses };
}

const asOutput = (o: object) => o as unknown as AudioOutput;

test("同一時間只播一個音效，之後只接最新的一個", () => {
  const { output, starts, buses } = fakeOutput();
  const player = createPlayer(() => asOutput(output), () => ({ on: true, volume: 50 }));
  player.unlock();
  const length = soundLength(soundNotes("brief", "depart"));

  player.play("brief", "depart");
  player.play("brief", "clear");
  player.play("brief", "wipe");
  assert.deepEqual(starts, [0, length, length]);
  assert.deepEqual(buses.map((b) => b.cut), [false, true, false]);
  assert.equal(buses[0]?.volume, 0.5);

  // 排隊的音效開始後算作播放中，新的接在它後面。
  output.currentTime = length + 0.01;
  player.play("brief", "forge");
  assert.equal(starts.at(-1), length * 2);
  assert.equal(buses[2]?.cut, false);

  player.stop();
  assert.deepEqual(buses.map((b) => b.cut), [false, true, true, true]);
  output.currentTime = 10;
  player.play("brief", "forge");
  assert.equal(starts.at(-1), 10);
});

test("關閉、音量 0、未解鎖或不允許播放時略過且不報錯", () => {
  const silent: [string, { on: boolean; volume: number }, string, boolean][] = [
    ["關閉", { on: false, volume: 50 }, "running", true],
    ["音量 0", { on: true, volume: 0 }, "running", true],
    ["還沒有使用者操作", { on: true, volume: 50 }, "running", false],
    ["瀏覽器暫停播放", { on: true, volume: 50 }, "suspended", true],
  ];
  for (const [name, settings, state, unlock] of silent) {
    const { output, starts } = fakeOutput(state);
    const player = createPlayer(() => asOutput(output), () => settings);
    if (unlock) player.unlock();
    player.play("mixed", "clear");
    assert.equal(starts.length, 0, name);
  }
  const broken = createPlayer(
    () => {
      throw new Error("不支援");
    },
    () => ({ on: true, volume: 50 }),
  );
  broken.unlock();
  broken.play("mixed", "clear");
});

test("音效設定記在瀏覽器，讀不到時用預設值", () => {
  const data = new Map<string, string>();
  const store = () => ({ getItem: (k: string) => data.get(k) ?? null, setItem: (k: string, v: string) => void data.set(k, v) });
  assert.deepEqual(loadSound(store), { on: true, volume: 50 });
  for (const sound of [{ on: false, volume: 0 }, { on: true, volume: 100 }]) {
    saveSound(store, sound);
    assert.deepEqual(loadSound(store), sound);
  }
  for (const bad of ["", "-1", "101", "3.5", "大聲"]) {
    data.set("swordspire.sound-volume", bad);
    assert.equal(loadSound(store).volume, 50, bad);
  }
  const blocked = () => {
    throw new Error("封鎖網站資料");
  };
  assert.deepEqual(loadSound(blocked), { on: true, volume: 50 });
  saveSound(blocked, { on: false, volume: 1 });
});
