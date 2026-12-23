package local

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/s9891326/swordspire"
	"github.com/s9891326/swordspire/internal/account"
	"github.com/s9891326/swordspire/internal/battle"
	"github.com/s9891326/swordspire/internal/content"
	"github.com/s9891326/swordspire/internal/gateway"
)

const waitLimit = 20 * time.Second

// memoryDisk 把存檔放在記憶體；fail 非 nil 時寫入失敗。
type memoryDisk struct {
	data []byte
	fail error
}

func (d *memoryDisk) Load(context.Context) ([]byte, error) { return d.data, nil }

func (d *memoryDisk) Save(_ context.Context, data []byte) error {
	if d.fail != nil {
		return d.fail
	}
	d.data = data
	return nil
}

func open(t *testing.T, disk Disk) *Store {
	t.Helper()
	s, err := Open(t.Context(), disk)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func newCharacter(t *testing.T, s *Store) {
	t.Helper()
	c := account.Character{Name: "測試者", WeaponID: "rapier", Level: 1, Items: map[string]int{"potion": 2},
		Equipment: []account.Equipment{{ItemID: "a", Slot: account.SlotMainHand}, {ItemID: "b"}}}
	if err := s.CreateCharacter(t.Context(), AccountID, c); err != nil {
		t.Fatal(err)
	}
}

func TestStoreCharacter(t *testing.T) {
	ctx := t.Context()
	disk := &memoryDisk{}
	s := open(t, disk)
	if _, err := s.Character(ctx, AccountID); !errors.Is(err, account.ErrNoCharacter) {
		t.Fatalf("沒有角色時 = %v", err)
	}
	newCharacter(t, s)
	if err := s.CreateCharacter(ctx, AccountID, account.Character{}); !errors.Is(err, account.ErrCharacterExists) {
		t.Fatalf("重複建立 = %v", err)
	}

	// 賣掉第一件、用完藥水、取得新裝備；新裝備的編號不重用。
	if _, err := s.UpdateCharacter(ctx, AccountID, func(c *account.Character) error {
		c.Name = "改名"
		c.Items["potion"] = 0
		c.Equipment = append(c.Equipment[1:], account.Equipment{ItemID: "c"})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	// 重新開啟後內容相同。
	c, err := open(t, disk).Character(ctx, AccountID)
	if err != nil {
		t.Fatal(err)
	}
	if c.Name != "測試者" || len(c.Items) != 0 || len(c.UnlockedStages) != 1 {
		t.Errorf("角色 = %+v", c)
	}
	if len(c.Equipment) != 2 || c.Equipment[0].ID != 2 || c.Equipment[1].ID != 3 || c.Equipment[1].Quality != 100 {
		t.Errorf("裝備 = %+v", c.Equipment)
	}
}

func TestStoreFailureKeepsState(t *testing.T) {
	boom := errors.New("失敗")
	tests := []struct {
		name   string
		disk   error
		change error
	}{
		{"修改被拒絕", nil, boom},
		{"寫入失敗", boom, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			disk := &memoryDisk{}
			s := open(t, disk)
			newCharacter(t, s)
			disk.fail = tt.disk
			_, err := s.UpdateCharacterOnce(t.Context(), AccountID, "buy-1", func(c *account.Character) error {
				c.Coins = 99
				return tt.change
			})
			if !errors.Is(err, boom) {
				t.Fatalf("錯誤 = %v", err)
			}
			disk.fail = nil
			// 失敗的請求可以重試。
			c, err := s.UpdateCharacterOnce(t.Context(), AccountID, "buy-1", func(c *account.Character) error {
				c.Coins++
				return nil
			})
			if err != nil || c.Coins != 1 {
				t.Errorf("晶幣 = %d（%v），want 1", c.Coins, err)
			}
		})
	}
}

func TestStoreOnce(t *testing.T) {
	disk := &memoryDisk{}
	s := open(t, disk)
	newCharacter(t, s)
	now := time.Now()
	add := func(s *Store) int {
		t.Helper()
		s.now = func() time.Time { return now }
		c, err := s.UpdateCharacterOnce(t.Context(), AccountID, "buy-1", func(c *account.Character) error {
			c.Coins++
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return c.Coins
	}
	add(s)
	if got := add(open(t, disk)); got != 1 {
		t.Errorf("重新開啟後重送：晶幣 = %d，want 1", got)
	}
	now = now.Add(receiptTTL + time.Second)
	if got := add(s); got != 2 {
		t.Errorf("超過保存期限後：晶幣 = %d，want 2", got)
	}
}

func TestOpenRejects(t *testing.T) {
	tests := []struct {
		name string
		data string
		want error
	}{
		{"版本較新", fmt.Sprintf(`{"version":%d}`, saveVersion+1), ErrNewerSave},
		{"沒有版本", `{}`, ErrBadSave},
		{"不是 JSON", `x`, ErrBadSave},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Open(t.Context(), &memoryDisk{data: []byte(tt.data)}); !errors.Is(err, tt.want) {
				t.Errorf("錯誤 = %v，want %v", err, tt.want)
			}
		})
	}
}

func TestStoreRuns(t *testing.T) {
	ctx := t.Context()
	s := open(t, &memoryDisk{})
	members := []account.RunMember{{AccountID: AccountID, Name: "測試者"}, {AccountID: 7, Name: "隊友"}}
	if err := s.SaveRun(ctx, account.TowerRun{BestFloor: 1, Members: members}); err != nil {
		t.Fatal(err)
	}
	newCharacter(t, s)
	for floor := range account.LeaderboardSize + 5 {
		if err := s.SaveRun(ctx, account.TowerRun{BestFloor: floor + 1, Members: members}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Leaderboard(ctx, account.LeaderboardSize)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != account.LeaderboardSize || got[0].Run.BestFloor != account.LeaderboardSize+5 || got[0].AccountID != AccountID {
		t.Errorf("紀錄 %d 筆，第一筆 %+v", len(got), got[0])
	}

	for i, want := range []bool{true, false} {
		if first, err := s.SaveFirstClear(ctx, 10, members); err != nil || first != want {
			t.Errorf("第 %d 次通過 = %v（%v），want %v", i+1, first, err, want)
		}
	}
	if _, err := s.SaveFirstClear(ctx, 20, members); err != nil {
		t.Fatal(err)
	}
	clears, err := s.FirstClears(ctx)
	if err != nil || len(clears) != 2 || clears[0].Floor != 20 {
		t.Errorf("首次通過 = %+v（%v）", clears, err)
	}
}

func TestStoreImport(t *testing.T) {
	ctx := t.Context()
	source := open(t, &memoryDisk{})
	newCharacter(t, source)
	accept := func(account.Character) error { return nil }
	tests := []struct {
		name  string
		data  []byte
		check func(account.Character) error
		want  error
	}{
		{"正常", source.Export(), accept, nil},
		{"角色不合法", source.Export(), func(account.Character) error { return errors.New("x") }, ErrBadSave},
		{"沒有角色", open(t, &memoryDisk{}).Export(), accept, ErrBadSave},
		{"版本較新", []byte(`{"version":99}`), accept, ErrNewerSave},
		{"不是存檔", []byte(`[]`), accept, ErrBadSave},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			disk := &memoryDisk{}
			target := open(t, disk)
			before := target.Export()
			if err := target.Import(ctx, tt.data, tt.check); !errors.Is(err, tt.want) {
				t.Fatalf("Import = %v，want %v", err, tt.want)
			}
			want := before
			if tt.want == nil {
				want = tt.data
			}
			if got := target.Export(); string(got) != string(want) {
				t.Errorf("匯入後 = %s，want %s", got, want)
			}
			if tt.want != nil && disk.data != nil {
				t.Error("失敗時不應寫入")
			}
		})
	}
}

func TestPipe(t *testing.T) {
	codes := make(chan int, 2)
	pipe := func() *Pipe {
		return NewPipe(func([]byte) error { return nil }, func(code int, _ string) { codes <- code })
	}
	ctx := t.Context()

	p := pipe()
	p.Receive([]byte("一"))
	p.Receive([]byte("二"))
	for _, want := range []string{"一", "二"} {
		if got, err := p.Read(ctx); err != nil || string(got) != want {
			t.Fatalf("Read = %q（%v），want %q", got, err, want)
		}
	}
	p.Hangup()
	if _, err := p.Read(ctx); !errors.Is(err, io.EOF) {
		t.Errorf("離線後 Read = %v", err)
	}
	if p.Write(ctx, nil) == nil || p.Ping(ctx) == nil {
		t.Error("離線後仍能寫入")
	}
	_ = p.CloseNow()
	if len(codes) != 0 {
		t.Error("對方離線後不應再通知關閉")
	}

	p = pipe()
	p.Receive(make([]byte, maxMessage+1))
	if got := <-codes; got != gateway.StatusPolicyViolation {
		t.Errorf("過長時關閉碼 = %d", got)
	}
	p = pipe()
	for range maxQueued + 1 {
		p.Receive([]byte("x"))
	}
	if got := <-codes; got != gateway.StatusPolicyViolation {
		t.Errorf("積壓時關閉碼 = %d", got)
	}
}

// TestCore 走過建立角色、出戰、回城，確認收穫寫進存檔。
func TestCore(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	fsys, err := swordspire.Content()
	if err != nil {
		t.Fatal(err)
	}
	c, err := content.Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	disk := &memoryDisk{}
	core, err := New(ctx, c, open(t, disk))
	if err != nil {
		t.Fatal(err)
	}
	defer core.Close()
	do := func(core *Core, method, path, body string, want int) []byte {
		t.Helper()
		status, data, err := core.Do(ctx, method, path, []byte(body))
		if err != nil || status != want {
			t.Fatalf("%s %s = %d %s（%v），want %d", method, path, status, data, err, want)
		}
		return data
	}
	do(core, http.MethodGet, "/api/session", "", http.StatusOK)
	do(core, http.MethodGet, "/api/battle/options", "", http.StatusOK)
	do(core, http.MethodGet, "/api/character", "", http.StatusNotFound)
	do(core, http.MethodPost, "/api/character", `{"name":"測試者","weapon":"rapier"}`, http.StatusCreated)

	out := make(chan []byte, 1024)
	p := NewPipe(func(data []byte) error { out <- data; return nil }, func(int, string) {})
	served := make(chan struct{})
	go func() { defer close(served); core.Connect(ctx, p) }()
	p.Receive([]byte(`{"type":"battle.start","seq":1,"data":{}}`))
	for ended := false; !ended; {
		var m struct {
			Type string
			Data json.RawMessage
		}
		select {
		case data := <-out:
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal("這趟沒有結束")
		}
		switch m.Type {
		case "error":
			t.Fatalf("收到錯誤 %s", m.Data)
		case battle.TypeIntermission:
			if err := core.Import(ctx, core.Export()); !errors.Is(err, ErrInRun) {
				t.Errorf("爬塔中匯入 = %v", err)
			}
			p.Receive([]byte(`{"type":"run.return","seq":2,"data":{}}`))
		case battle.TypeEvents, battle.TypeSnapshot:
			var u battle.Update
			if err := json.Unmarshal(m.Data, &u); err != nil {
				t.Fatal(err)
			}
			ended = u.Ended
		}
	}
	p.Hangup()
	<-served
	// 匯出的存檔通過自己的檢查。
	if err := core.Import(ctx, core.Export()); err != nil {
		t.Errorf("匯入自己匯出的存檔: %v", err)
	}

	again, err := New(ctx, c, open(t, disk))
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	var body struct {
		Record account.Record
	}
	data := do(again, http.MethodGet, "/api/character", "", http.StatusOK)
	if err := json.Unmarshal(data, &body); err != nil {
		t.Fatal(err)
	}
	if body.Record.Clears+body.Record.Wipes == 0 {
		t.Errorf("重新開啟後沒有戰鬥紀錄：%s", data)
	}
}
