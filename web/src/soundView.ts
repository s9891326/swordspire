// 「設定」選單的音效開關與音量，並把播放器接上瀏覽器的 Web Audio。
import { byId } from "./dom.ts";
import { loadSound, saveSound } from "./preference.ts";
import { createPlayer, type SoundPlayer } from "./sound.ts";

type Store = Pick<Storage, "getItem" | "setItem">;

/** 綁定音效設定，只需呼叫一次。 */
export function bindSound(store: () => Store): SoundPlayer {
  // 儲存空間無法使用時，這次的選擇仍留在記憶體。
  let settings = loadSound(store);
  const player = createPlayer(
    () => new AudioContext(),
    () => settings,
  );
  const on = byId<HTMLInputElement>("sound-on");
  const volume = byId<HTMLInputElement>("sound-volume");
  const show = () => {
    on.checked = settings.on;
    volume.value = String(settings.volume);
    volume.disabled = !settings.on;
    byId("sound-level").textContent = String(settings.volume);
  };
  const change = () => {
    settings = { on: on.checked, volume: Number(volume.value) };
    saveSound(store, settings);
    if (!settings.on || settings.volume === 0) player.stop();
    show();
  };
  on.addEventListener("change", change);
  volume.addEventListener("input", change);
  for (const type of ["pointerdown", "keydown"]) document.addEventListener(type, () => player.unlock(), { capture: true });
  show();
  return player;
}
