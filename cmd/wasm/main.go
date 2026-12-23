//go:build js && wasm

// Command wasm 是靜態網頁版的進入點，在瀏覽器的 Web Worker 執行（docs/requirements/08-static-web.md）。
//
// 目前只提供技術驗證（WEB-01）：頁面送來 {type: "trial"} 時打完一場單人戰鬥並回報結果。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"os"
	"syscall/js"
	"time"

	"github.com/s9891326/swordspire"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
)

// trialWeapon 是試打使用的武器種類。
const trialWeapon = "sword_shield"

// trialAttack 是試打的武器攻擊力，等於初始武器。
const trialAttack = 8

func main() {
	if err := run(); err != nil {
		slog.Error("啟動失敗", "error", err)
		post(map[string]any{"type": "failed", "message": err.Error()})
		os.Exit(1)
	}
}

func run() error {
	start := time.Now()
	fsys, err := swordspire.Content()
	if err != nil {
		return err
	}
	c, err := content.Load(fsys)
	if err != nil {
		return fmt.Errorf("載入遊戲內容: %w", err)
	}
	js.Global().Set("onmessage", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if args[0].Get("data").Get("type").String() == "trial" {
			// 事件回呼不可阻塞，戰鬥在另一個 goroutine 執行。
			go trial(c)
		}
		return nil
	}))
	post(map[string]any{"type": "ready", "load_ms": milliseconds(start)})
	select {}
}

// trial 打第 1 關並回報戰報行數與耗時。
func trial(c *content.Content) {
	start := time.Now()
	base := c.Character.Base
	hero := battle.Hero{
		Name: "試煉者", WeaponID: trialWeapon, SkillIDs: c.Weapons[trialWeapon].SkillIDs,
		HP: base.HP, SP: base.SP, Strength: base.Strength, Agility: base.Agility, Attack: trialAttack,
	}
	rng := rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	room, err := battle.New(c, []battle.Hero{hero}, rng, battle.WithInstant())
	if err != nil {
		post(map[string]any{"type": "failed", "message": err.Error()})
		return
	}
	sub := room.Subscribe(battle.PlayerID(0), content.StyleMixed)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ticker := time.NewTicker(battle.TickInterval)
	defer ticker.Stop()
	go room.Run(ctx, ticker.C)

	var lines []any
	ended := false
	for m := range sub.Messages() {
		if u, ok := m.Data.(battle.Update); ok {
			for _, l := range u.Lines {
				lines = append(lines, l.Text)
			}
			ended = ended || u.Ended
		}
		// 過關進入整備點，或全滅時這場戰鬥就打完了。
		if m.Type == battle.TypeIntermission || ended {
			break
		}
	}
	post(map[string]any{"type": "trial", "battle_ms": milliseconds(start), "lines": lines})
}

func milliseconds(start time.Time) float64 {
	return float64(time.Since(start).Microseconds()) / 1000
}

// post 把 message 送給頁面。
func post(message map[string]any) { js.Global().Call("postMessage", message) }
