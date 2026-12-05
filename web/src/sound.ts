// 音效（UI-14）：事件、各戰報風格的音符與播放排程。以 Web Audio 合成，不使用音檔。
// 不碰 DOM；AudioContext 由呼叫端提供，供單元測試。
import type { ServerMessage } from "./protocol.ts";
import type { Battle } from "./state.ts";

export type SoundEvent = "depart" | "fight" | "clear" | "wipe" | "forge" | "enhanced" | "enhance_failed";

export interface Note {
  freq: number;
  /** 起點與長度（秒），相對於音效開始。 */
  start: number;
  length: number;
  wave: "sine" | "triangle" | "square" | "sawtooth";
  /** 相對音量（0～1），再乘上玩家設定的音量。 */
  gain: number;
}

/** 各事件的旋律：相對中央 C 的半音。上行代表好結果，下行代表壞結果。 */
const motifs: Record<SoundEvent, number[]> = {
  depart: [0, 7, 12],
  fight: [7, 7],
  clear: [4, 7, 16],
  wipe: [3, -2, -9],
  forge: [12, 0, 19],
  enhanced: [9, 14, 21],
  enhance_failed: [1, -5],
};

const pitch = (semitone: number) => 261.63 * 2 ** (semitone / 12);

const note = (semitone: number, start: number, length: number, wave: Note["wave"], gain: number): Note => ({
  freq: pitch(semitone),
  start,
  length,
  wave,
  gain,
});

/** 簡潔：單音短提示，取旋律的最後一個音。 */
function brief(motif: number[]): Note[] {
  return [note(motif.at(-1) ?? 0, 0, 0.15, "sine", 0.6)];
}

/** 混合：旋律的兩三個音依序響起。 */
function mixed(motif: number[]): Note[] {
  return motif.map((s, i) => note(s, i * 0.12, i === motif.length - 1 ? 0.3 : 0.12, "triangle", 0.6));
}

/** 熱血小說：琶音疊成和弦，加低八度根音與較長尾音。 */
function novel(motif: number[]): Note[] {
  const chord = motif.map((s, i) => note(s, i * 0.1, 1.3 - i * 0.1, "triangle", 0.35));
  return [note((motif[0] ?? 0) - 12, 0, 1.3, "sine", 0.4), ...chord];
}

/** 實況轉播：兩下短促的起奏後吹出旋律，每個音疊上五度的號角感。 */
function live(motif: number[]): Note[] {
  const first = motif[0] ?? 0;
  const calls = [first, first, ...motif];
  return calls.flatMap((s, i) => {
    const start = i < 2 ? i * 0.08 : 0.16 + (i - 2) * 0.14;
    const length = i < 2 ? 0.06 : i === calls.length - 1 ? 0.4 : 0.13;
    return [note(s, start, length, "sawtooth", 0.25), note(s + 7, start, length, "square", 0.12)];
  });
}

const voices: Record<string, (motif: number[]) => Note[]> = { brief, mixed, novel, live };

/** 一個事件在指定戰報風格下的音符；不認得的風格用混合。 */
export function soundNotes(style: string, event: SoundEvent): Note[] {
  return (voices[style] ?? mixed)(motifs[event]);
}

export function soundLength(notes: Note[]): number {
  return Math.max(0, ...notes.map((n) => n.start + n.length));
}

/**
 * 一則伺服器訊息該播的戰鬥音效；before 是套用訊息前的戰鬥。
 * 只有出發看快照（房間啟動前的第 0 tick），其餘看 battle.events 的階段變化，
 * 所以重新連線、切換風格與重看戰報的快照不會補播。
 */
export function battleSound(before: Battle | null, message: ServerMessage): SoundEvent | null {
  if (message.type === "battle.snapshot") {
    const { tick, phase } = message.data;
    // 同一趟在第 0 tick 換風格會再收到快照，不能算第二次出發。
    const sameRun = before !== null && !before.ended && before.tick === 0;
    return tick === 0 && phase === "fight" && !sameRun ? "depart" : null;
  }
  if (message.type !== "battle.events" || !before || before.ended) return null;
  const next = message.data;
  if (before.phase === "rest") {
    // 連續推進只在停下後依結果播一次。
    return next.phase === "fight" && !next.advancing ? "fight" : null;
  }
  if (before.phase !== "fight") return null;
  if (next.phase === "rest") return "clear";
  if (next.phase === "over") return next.victory ? "clear" : "wipe";
  return null;
}

export interface SoundSettings {
  on: boolean;
  /** 0～100。 */
  volume: number;
}

/** Web Audio 中用到的部分。 */
export interface AudioOutput {
  readonly state: string;
  readonly currentTime: number;
  readonly destination: AudioNode;
  resume(): Promise<void>;
  createGain(): GainNode;
  createOscillator(): OscillatorNode;
}

interface Playing {
  start: number;
  end: number;
  bus: GainNode;
}

export interface SoundPlayer {
  /** 使用者操作時呼叫：瀏覽器這時才允許開始播放。 */
  unlock(): void;
  play(style: string, event: SoundEvent): void;
  stop(): void;
}

/**
 * 同一時間只播一個音效：播放中又有新的就接在後面，只保留最新的一個。
 * 立即結算時出發與結果幾乎同時到達，直接切掉前一個會聽不到出發。
 */
export function createPlayer(open: () => AudioOutput, settings: () => SoundSettings): SoundPlayer {
  let output: AudioOutput | null = null;
  let current: Playing | null = null;
  let queued: Playing | null = null;

  function schedule(out: AudioOutput, notes: Note[], volume: number, start: number): Playing {
    const bus = out.createGain();
    bus.gain.value = volume / 100;
    bus.connect(out.destination);
    for (const n of notes) {
      const from = start + n.start;
      const to = from + n.length;
      const envelope = out.createGain();
      envelope.gain.setValueAtTime(0, from);
      envelope.gain.linearRampToValueAtTime(n.gain * 0.4, from + 0.01);
      envelope.gain.linearRampToValueAtTime(0, to);
      envelope.connect(bus);
      const oscillator = out.createOscillator();
      oscillator.type = n.wave;
      oscillator.frequency.value = n.freq;
      oscillator.connect(envelope);
      oscillator.start(from);
      oscillator.stop(to);
    }
    return { start, end: start + soundLength(notes), bus };
  }

  function stop(): void {
    current?.bus.disconnect();
    queued?.bus.disconnect();
    current = queued = null;
  }

  return {
    unlock() {
      try {
        output ??= open();
        if (output.state !== "running") output.resume().catch(() => {});
      } catch {
        // 瀏覽器不支援 Web Audio 時維持無聲。
      }
    },
    play(style, event) {
      const { on, volume } = settings();
      // 還沒有使用者操作、瀏覽器不允許播放時略過，之後也不補播。
      if (!on || volume <= 0 || !output || output.state !== "running") return;
      try {
        const now = output.currentTime;
        if (queued && queued.start <= now) [current, queued] = [queued, null];
        const notes = soundNotes(style, event);
        if (current && current.end > now) {
          queued?.bus.disconnect();
          queued = schedule(output, notes, volume, current.end);
        } else {
          current = schedule(output, notes, volume, now);
        }
      } catch {
        // 播放失敗不影響遊戲。
      }
    },
    stop,
  };
}
