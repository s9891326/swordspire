package account

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// 好友的數量上限（PTY-16）。
const (
	MaxFriends          = 50
	MaxOutgoingRequests = 20 // 自己送出、等待回覆的邀請
	MaxIncomingRequests = 50 // 收到、尚未回覆的邀請
)

var (
	// ErrFriendNotFound 表示沒有這個名稱的角色。
	ErrFriendNotFound = errors.New("找不到這個角色")
	// ErrFriendSelf 表示對象是自己。
	ErrFriendSelf = errors.New("不能加自己為好友")
	// ErrAlreadyFriends 表示雙方已經是好友。
	ErrAlreadyFriends = errors.New("你們已經是好友")
	// ErrAlreadyRequested 表示已經送出過邀請。
	ErrAlreadyRequested = errors.New("已經送出好友邀請，等待對方回覆")
	// ErrNoRequest 表示沒有可操作的邀請。
	ErrNoRequest = errors.New("沒有這則好友邀請")
	// ErrNotFriends 表示對方不是好友。
	ErrNotFriends = errors.New("你們不是好友")
	// ErrFriendsFull 表示自己的好友已滿。
	ErrFriendsFull = errors.New("你的好友已達上限")
	// ErrTargetFriendsFull 表示對方的好友已滿。
	ErrTargetFriendsFull = errors.New("對方的好友已達上限")
	// ErrRequestsFull 表示自己送出的邀請已滿。
	ErrRequestsFull = errors.New("送出的好友邀請已達上限，請先收回一些")
	// ErrTargetRequestsFull 表示對方收到的邀請已滿。
	ErrTargetRequestsFull = errors.New("對方的好友邀請已滿")
)

// LinkState 是自己與另一個角色的關係。
type LinkState int

const (
	LinkNone     LinkState = iota // 沒有關係
	LinkOutgoing                  // 自己送出邀請，等待回覆
	LinkIncoming                  // 對方送來邀請
	LinkFriends                   // 好友
)

// Link 是修改關係時依據的狀態。
type Link struct {
	State    LinkState
	Friends  int // 自己的好友數
	Outgoing int // 自己等待回覆的邀請數
	// OtherFriends 與 OtherIncoming 是對方的好友數與尚未回覆的收到邀請數。
	OtherFriends  int
	OtherIncoming int
}

// FriendEntry 是與自己有關係的一個角色。
type FriendEntry struct {
	AccountID int64
	Name      string
	Level     int
	WeaponID  string
	State     LinkState
}

// FriendStore 保存好友關係。自己沒有角色時兩個方法都回傳 ErrNoCharacter。
type FriendStore interface {
	// Friendships 列出所有與帳號角色有好友或邀請關係的角色。
	Friendships(ctx context.Context, accountID int64) ([]FriendEntry, error)
	// UpdateFriendship 在單一 transaction 中鎖定雙方角色，以 change 修改 Link.State 並保存，
	// 回傳對方的帳號。name 不分大小寫；沒有該角色回傳 ErrFriendNotFound，
	// 是自己回傳 ErrFriendSelf。change 回傳錯誤時不保存。
	UpdateFriendship(ctx context.Context, accountID int64, name string, change func(*Link) error) (int64, error)
}

// Friends 管理好友關係（PTY-16）。
type Friends struct {
	store FriendStore
}

// NewFriends 建立 Friends。
func NewFriends(store FriendStore) *Friends {
	return &Friends{store: store}
}

// List 列出好友與邀請，依角色名稱排序。
func (f *Friends) List(ctx context.Context, accountID int64) ([]FriendEntry, error) {
	entries, err := f.store.Friendships(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("讀取好友: %w", err)
	}
	slices.SortFunc(entries, func(a, b FriendEntry) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return entries, nil
}

// Request 送出好友邀請；對方已經邀請自己時直接成為好友。回傳對方的帳號。
func (f *Friends) Request(ctx context.Context, accountID int64, name string) (int64, error) {
	return f.update(ctx, accountID, name, func(l *Link) error {
		switch l.State {
		case LinkFriends:
			return ErrAlreadyFriends
		case LinkOutgoing:
			return ErrAlreadyRequested
		case LinkIncoming:
			return befriend(l)
		}
		switch {
		case l.Friends >= MaxFriends:
			return ErrFriendsFull
		case l.OtherFriends >= MaxFriends:
			return ErrTargetFriendsFull
		case l.Outgoing >= MaxOutgoingRequests:
			return ErrRequestsFull
		case l.OtherIncoming >= MaxIncomingRequests:
			return ErrTargetRequestsFull
		}
		l.State = LinkOutgoing
		return nil
	})
}

// Accept 接受收到的邀請。回傳對方的帳號。
func (f *Friends) Accept(ctx context.Context, accountID int64, name string) (int64, error) {
	return f.update(ctx, accountID, name, func(l *Link) error {
		if l.State != LinkIncoming {
			return ErrNoRequest
		}
		return befriend(l)
	})
}

// Decline 拒絕收到的邀請。回傳對方的帳號。
func (f *Friends) Decline(ctx context.Context, accountID int64, name string) (int64, error) {
	return f.update(ctx, accountID, name, unlink(LinkIncoming, ErrNoRequest))
}

// Cancel 收回自己送出的邀請。回傳對方的帳號。
func (f *Friends) Cancel(ctx context.Context, accountID int64, name string) (int64, error) {
	return f.update(ctx, accountID, name, unlink(LinkOutgoing, ErrNoRequest))
}

// Remove 刪除好友。回傳對方的帳號。
func (f *Friends) Remove(ctx context.Context, accountID int64, name string) (int64, error) {
	return f.update(ctx, accountID, name, unlink(LinkFriends, ErrNotFriends))
}

// Friend 回傳名稱是 name 的好友的帳號；不是好友時回傳 ErrNotFriends。
func (f *Friends) Friend(ctx context.Context, accountID int64, name string) (int64, error) {
	entries, err := f.store.Friendships(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("讀取好友: %w", err)
	}
	for _, e := range entries {
		if e.State == LinkFriends && strings.EqualFold(e.Name, name) {
			return e.AccountID, nil
		}
	}
	return 0, ErrNotFriends
}

func (f *Friends) update(ctx context.Context, accountID int64, name string, change func(*Link) error) (int64, error) {
	if name == "" {
		return 0, ErrFriendNotFound
	}
	other, err := f.store.UpdateFriendship(ctx, accountID, name, change)
	if err != nil {
		return 0, fmt.Errorf("修改好友關係: %w", err)
	}
	return other, nil
}

// befriend 讓收到的邀請成立。
func befriend(l *Link) error {
	switch {
	case l.Friends >= MaxFriends:
		return ErrFriendsFull
	case l.OtherFriends >= MaxFriends:
		return ErrTargetFriendsFull
	}
	l.State = LinkFriends
	return nil
}

// unlink 移除狀態為 want 的關係，否則回傳 missing。
func unlink(want LinkState, missing error) func(*Link) error {
	return func(l *Link) error {
		if l.State != want {
			return missing
		}
		l.State = LinkNone
		return nil
	}
}
