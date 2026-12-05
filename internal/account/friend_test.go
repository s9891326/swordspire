package account

import (
	"context"
	"errors"
	"testing"
)

// linkStore 以固定的 Link 套用 change，記下保存的結果。
type linkStore struct {
	link    Link
	saved   LinkState
	entries []FriendEntry
}

func (s *linkStore) Friendships(context.Context, int64) ([]FriendEntry, error) {
	return s.entries, nil
}

func (s *linkStore) UpdateFriendship(_ context.Context, _ int64, _ string, change func(*Link) error) (int64, error) {
	link := s.link
	if err := change(&link); err != nil {
		return 0, err
	}
	s.saved = link.State
	return 2, nil
}

func TestFriendRules(t *testing.T) {
	request, accept := (*Friends).Request, (*Friends).Accept
	decline, cancel, remove := (*Friends).Decline, (*Friends).Cancel, (*Friends).Remove
	tests := []struct {
		name string
		act  func(*Friends, context.Context, int64, string) (int64, error)
		link Link
		want LinkState
		err  error
	}{
		{"送出邀請", request, Link{}, LinkOutgoing, nil},
		{"對方已邀請時直接成為好友", request, Link{State: LinkIncoming}, LinkFriends, nil},
		{"重複送出", request, Link{State: LinkOutgoing}, 0, ErrAlreadyRequested},
		{"已是好友", request, Link{State: LinkFriends}, 0, ErrAlreadyFriends},
		{"上限前一個仍可送出", request, Link{
			Friends: MaxFriends - 1, OtherFriends: MaxFriends - 1,
			Outgoing: MaxOutgoingRequests - 1, OtherIncoming: MaxIncomingRequests - 1,
		}, LinkOutgoing, nil},
		{"自己好友已滿", request, Link{Friends: MaxFriends}, 0, ErrFriendsFull},
		{"對方好友已滿", request, Link{OtherFriends: MaxFriends}, 0, ErrTargetFriendsFull},
		{"送出的邀請已滿", request, Link{Outgoing: MaxOutgoingRequests}, 0, ErrRequestsFull},
		{"對方收到的邀請已滿", request, Link{OtherIncoming: MaxIncomingRequests}, 0, ErrTargetRequestsFull},
		{"接受", accept, Link{State: LinkIncoming}, LinkFriends, nil},
		{"接受時自己已滿", accept, Link{State: LinkIncoming, Friends: MaxFriends}, 0, ErrFriendsFull},
		{"接受時對方已滿", accept, Link{State: LinkIncoming, OtherFriends: MaxFriends}, 0, ErrTargetFriendsFull},
		{"不能接受自己送出的", accept, Link{State: LinkOutgoing}, 0, ErrNoRequest},
		{"拒絕", decline, Link{State: LinkIncoming}, LinkNone, nil},
		{"不能拒絕好友", decline, Link{State: LinkFriends}, 0, ErrNoRequest},
		{"收回", cancel, Link{State: LinkOutgoing}, LinkNone, nil},
		{"不能收回對方的邀請", cancel, Link{State: LinkIncoming}, 0, ErrNoRequest},
		{"刪除好友", remove, Link{State: LinkFriends}, LinkNone, nil},
		{"刪除非好友", remove, Link{State: LinkOutgoing}, 0, ErrNotFriends},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &linkStore{link: tt.link}
			other, err := tt.act(NewFriends(store), context.Background(), 1, "對方")
			if !errors.Is(err, tt.err) {
				t.Fatalf("err = %v，want %v", err, tt.err)
			}
			if err == nil && (other != 2 || store.saved != tt.want) {
				t.Fatalf("other = %d，狀態 = %v，want %v", other, store.saved, tt.want)
			}
		})
	}
}

func TestFriendLookup(t *testing.T) {
	f := NewFriends(&linkStore{entries: []FriendEntry{
		{AccountID: 3, Name: "bob", State: LinkFriends},
		{AccountID: 4, Name: "Carol", State: LinkIncoming},
		{AccountID: 2, Name: "Alice", State: LinkFriends},
	}})
	ctx := context.Background()
	list, err := f.List(ctx, 1)
	if err != nil || len(list) != 3 || list[0].Name != "Alice" || list[1].Name != "bob" {
		t.Fatalf("清單 = %+v %v", list, err)
	}
	if id, err := f.Friend(ctx, 1, "BOB"); err != nil || id != 3 {
		t.Errorf("好友 = %d %v", id, err)
	}
	if _, err := f.Friend(ctx, 1, "Carol"); !errors.Is(err, ErrNotFriends) {
		t.Errorf("邀請中的對象 err = %v", err)
	}
	if _, err := f.Request(ctx, 1, ""); !errors.Is(err, ErrFriendNotFound) {
		t.Errorf("空名稱 err = %v", err)
	}
}
