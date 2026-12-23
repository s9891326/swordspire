//go:build js && wasm

package main

import (
	"context"
	"errors"
	"fmt"
	"syscall/js"
)

// IndexedDB 的資料庫、物件存放區與存檔的鍵。
const (
	dbName    = "swordspire"
	dbStore   = "save"
	dbKey     = "current"
	dbVersion = 1
)

// browserDisk 把存檔放在 IndexedDB。
type browserDisk struct{ db js.Value }

// openDisk 開啟 IndexedDB，第一次使用時建立。
func openDisk(ctx context.Context) (*browserDisk, error) {
	factory := js.Global().Get("indexedDB")
	if !factory.Truthy() {
		return nil, errors.New("這個瀏覽器不能保存進度")
	}
	request := factory.Call("open", dbName, dbVersion)
	upgrade := js.FuncOf(func(js.Value, []js.Value) any {
		request.Get("result").Call("createObjectStore", dbStore)
		return nil
	})
	defer upgrade.Release()
	request.Set("onupgradeneeded", upgrade)
	if err := await(ctx, request, "onsuccess", "onerror"); err != nil {
		return nil, fmt.Errorf("開啟 IndexedDB: %w", err)
	}
	return &browserDisk{db: request.Get("result")}, nil
}

// Load 讀取存檔；沒有存檔時回傳 nil。
func (d *browserDisk) Load(ctx context.Context) ([]byte, error) {
	request := d.db.Call("transaction", dbStore).Call("objectStore", dbStore).Call("get", dbKey)
	if err := await(ctx, request, "onsuccess", "onerror"); err != nil {
		return nil, fmt.Errorf("讀取 IndexedDB: %w", err)
	}
	result := request.Get("result")
	if result.IsUndefined() {
		return nil, nil
	}
	return []byte(result.String()), nil
}

// Save 在單一 transaction 中取代存檔，完成後才返回。
func (d *browserDisk) Save(ctx context.Context, data []byte) error {
	tx := d.db.Call("transaction", dbStore, "readwrite")
	tx.Call("objectStore", dbStore).Call("put", string(data), dbKey)
	// 空間不足等錯誤在 transaction 中止時才會出現。
	if err := await(ctx, tx, "oncomplete", "onabort"); err != nil {
		return fmt.Errorf("寫入 IndexedDB: %w", err)
	}
	return nil
}

// await 等待 target 的成功或失敗事件。不可在事件回呼中呼叫。
func await(ctx context.Context, target js.Value, success, failure string) error {
	done := make(chan error, 1)
	resolve := js.FuncOf(func(js.Value, []js.Value) any {
		done <- nil
		return nil
	})
	defer resolve.Release()
	reject := js.FuncOf(func(js.Value, []js.Value) any {
		err := errors.New("瀏覽器拒絕存取")
		if reason := target.Get("error"); reason.Truthy() {
			err = errors.New(reason.Get("message").String())
		}
		done <- err
		return nil
	})
	defer reject.Release()
	target.Set(success, resolve)
	target.Set(failure, reject)
	defer func() {
		target.Set(success, js.Null())
		target.Set(failure, js.Null())
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}
