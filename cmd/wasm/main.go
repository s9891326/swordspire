//go:build js && wasm

// Command wasm 是靜態網頁版的進入點，在瀏覽器的 Web Worker 執行（docs/requirements/08-static-web.md）。
//
// 與頁面以 postMessage 溝通，訊息是 JSON 物件，定義見 web/src/static/core.ts。
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"syscall/js"

	"github.com/s9891326/swordspire"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/local"
	"github.com/s9891326/swordspire/internal/pipe"
)

// version 由建置腳本以 -ldflags 設定。
var version = "dev"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))
	if err := start(context.Background()); err != nil {
		slog.Error("啟動失敗", "error", err)
		message := "遊戲啟動失敗：" + err.Error()
		if errors.Is(err, local.ErrNewerSave) {
			message = local.ErrNewerSave.Error()
		}
		post(map[string]any{"type": "failed", "message": message})
		os.Exit(1)
	}
	select {} // 之後由事件回呼驅動
}

// start 載入內容與存檔，開始接收頁面的訊息。
func start(ctx context.Context) error {
	fsys, err := swordspire.Content()
	if err != nil {
		return err
	}
	c, err := content.Load(fsys)
	if err != nil {
		return fmt.Errorf("載入遊戲內容: %w", err)
	}
	disk, err := openDisk(ctx)
	if err != nil {
		return err
	}
	store, err := local.Open(ctx, disk)
	if err != nil {
		return err
	}
	core, err := local.New(ctx, c, store, local.Options{Network: network{}, Friends: friendNetwork{}, Version: version})
	if err != nil {
		return err
	}
	b := &bridge{ctx: ctx, core: core, sockets: map[int]*pipe.Pipe{}}
	js.Global().Set("onmessage", js.FuncOf(func(_ js.Value, args []js.Value) any {
		b.receive(args[0].Get("data"))
		return nil
	}))
	post(map[string]any{"type": "ready", "version": version})
	return nil
}

// bridge 把頁面的訊息交給遊戲核心。receive 只在事件回呼中執行，不可阻塞。
type bridge struct {
	ctx  context.Context
	core *local.Core
	// sockets 是頁面開啟的即時連線，只由 receive 存取。
	sockets map[int]*pipe.Pipe
}

func (b *bridge) receive(m js.Value) {
	switch m.Get("type").String() {
	case "request":
		go b.request(m.Get("id").Int(), m.Get("method").String(), m.Get("path").String(), m.Get("body").String())
	case "export":
		post(map[string]any{"type": "exported", "id": m.Get("id").Int(), "save": string(b.core.Export())})
	case "import":
		go b.importSave(m.Get("id").Int(), m.Get("save").String())
	case "socket.open":
		id := m.Get("socket").Int()
		p := pipe.New(func(data []byte) error {
			post(map[string]any{"type": "socket.message", "socket": id, "text": string(data)})
			return nil
		}, func(code int, reason string) {
			post(map[string]any{"type": "socket.close", "socket": id, "code": code, "reason": reason})
		})
		b.sockets[id] = p
		go b.core.Connect(b.ctx, p)
		post(map[string]any{"type": "socket.open", "socket": id})
	case "socket.send":
		if p := b.sockets[m.Get("socket").Int()]; p != nil {
			p.Receive([]byte(m.Get("text").String()))
		}
	case "peer.open":
		b.core.Node().LinkOpened(m.Get("link").Int())
	case "peer.text":
		b.core.Node().LinkText(m.Get("link").Int(), []byte(m.Get("text").String()))
	case "peer.closed":
		b.core.Node().LinkClosed(m.Get("link").Int())
	case "peer.failed":
		b.core.Node().JoinFailed(m.Get("message").String())
	case "friend.open":
		b.core.Node().FriendOpened(m.Get("link").Int(), m.Get("room").String())
	case "friend.text":
		b.core.Node().FriendText(m.Get("link").Int(), []byte(m.Get("text").String()))
	case "friend.closed":
		b.core.Node().FriendClosed(m.Get("link").Int())
	case "friend.relays":
		b.core.Node().SetRelays(m.Get("online").Bool())
	case "peer.resume":
		b.core.Node().Resume(m.Get("code").String())
	case "socket.close":
		id := m.Get("socket").Int()
		if p := b.sockets[id]; p != nil {
			delete(b.sockets, id)
			p.Hangup()
		}
	}
}

func (b *bridge) request(id int, method, path, body string) {
	status, data, err := b.core.Do(b.ctx, method, path, []byte(body))
	if err != nil {
		slog.Error("請求失敗", "path", path, "error", err)
		status, data = 500, nil
	}
	post(map[string]any{"type": "response", "id": id, "status": status, "body": string(data)})
}

// importSave 取代存檔並回報結果；error 為空代表成功。
func (b *bridge) importSave(id int, save string) {
	message := ""
	if err := b.core.Import(b.ctx, []byte(save)); err != nil {
		message = err.Error()
	}
	post(map[string]any{"type": "imported", "id": id, "error": message})
}

// network 請頁面操作與其他玩家的連線（WebRTC 只能在頁面使用）。
type network struct{}

func (network) Host(code string) { post(map[string]any{"type": "peer.host", "code": code}) }
func (network) Join(code string) { post(map[string]any{"type": "peer.join", "code": code}) }
func (network) Joined()          { post(map[string]any{"type": "peer.joined"}) }
func (network) Leave()           { post(map[string]any{"type": "peer.leave"}) }
func (network) Close(link int)   { post(map[string]any{"type": "peer.close", "link": link}) }
func (network) Remember(code string) {
	post(map[string]any{"type": "peer.remember", "code": code})
}
func (network) Send(link int, data []byte) {
	post(map[string]any{"type": "peer.send", "link": link, "text": string(data)})
}

// friendNetwork 請頁面操作與好友的連線。
type friendNetwork struct{}

func (friendNetwork) Rooms(rooms []string) {
	list := make([]any, len(rooms))
	for i, room := range rooms {
		list[i] = room
	}
	post(map[string]any{"type": "friend.rooms", "rooms": list})
}
func (friendNetwork) Close(link int) { post(map[string]any{"type": "friend.close", "link": link}) }
func (friendNetwork) Send(link int, data []byte) {
	post(map[string]any{"type": "friend.send", "link": link, "text": string(data)})
}

// post 把 message 送給頁面。
func post(message map[string]any) { js.Global().Call("postMessage", message) }
