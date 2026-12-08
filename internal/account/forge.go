package account

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/s9891326/swordspire/internal/content"
)

// forgeSaltName 是鑄造鹽值在資料庫中的名稱。
const forgeSaltName = "forge_salt"

// forgeZone 決定「同一天」的時區（Asia/Taipei）。台灣沒有日光節約時間，用固定時差就不需要時區資料庫。
var forgeZone = time.FixedZone("Asia/Taipei", 8*60*60)

// SecretStore 保存伺服器的機密值。
type SecretStore interface {
	// Secret 回傳名為 name 的值；還沒有時先把 candidate 存進去再回傳。
	Secret(ctx context.Context, name string, candidate []byte) ([]byte, error)
}

// LoadForgeSalt 取得鑄造鹽值；伺服器第一次啟動時隨機產生並保存。
func LoadForgeSalt(ctx context.Context, store SecretStore) ([]byte, error) {
	candidate := make([]byte, sha256.Size)
	if _, err := rand.Read(candidate); err != nil {
		return nil, fmt.Errorf("產生鑄造鹽值: %w", err)
	}
	salt, err := store.Secret(ctx, forgeSaltName, candidate)
	if err != nil {
		return nil, fmt.Errorf("讀取鑄造鹽值: %w", err)
	}
	return salt, nil
}

// WithForgeSalt 設定命名鑄劍的保密鹽值，回傳 s 本身。
func (s *Characters) WithForgeSalt(salt []byte) *Characters {
	s.salt = salt
	return s
}

// WithClock 換掉決定鑄造日期的時鐘（測試用），回傳 s 本身。預設是 time.Now。
func (s *Characters) WithClock(now func() time.Time) *Characters {
	s.now = now
	return s
}

func (s *Characters) today() string {
	now := time.Now
	if s.now != nil {
		now = s.now
	}
	return now().In(forgeZone).Format(time.DateOnly)
}

// normalizeName 檢查並整理武器名稱：去掉前後空白、做 NFKC 正規化，只能是中文、英文字母與數字。
// name 是顯示用的名字；key 是決定能力值用的名字，英文不分大小寫。
func normalizeName(raw string, maxLength int) (name, key string, err error) {
	name = norm.NFKC.String(strings.TrimSpace(raw))
	valid := utf8.ValidString(raw)
	for _, r := range name {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
		valid = valid && (letter || unicode.Is(unicode.Han, r))
	}
	if n := utf8.RuneCountInString(name); !valid || n < 1 || n > maxLength {
		return "", "", &InputError{Message: fmt.Sprintf("武器名稱需為 1～%d 個中文字、英文字母或數字", maxLength)}
	}
	return name, strings.ToLower(name), nil
}

// forgePercents 以鹽值對日期、道具與名字做 HMAC-SHA256，換算出攻擊、力量、敏捷的百分比。
func forgePercents(salt []byte, date, itemID, key string, q content.QualityRange) (attack, strength, agility int) {
	h := hmac.New(sha256.New, salt)
	// 以 NUL 分隔，三段內容都不含 NUL，不會拼出相同的輸入。
	h.Write([]byte(date + "\x00" + itemID + "\x00" + key))
	sum := h.Sum(nil)
	// 每項取 8 個位元組；範圍遠小於 2^64，取餘數的偏差可忽略。
	roll := func(i int) int {
		return q.Min + int(binary.BigEndian.Uint64(sum[i*8:])%uint64(q.Max-q.Min+1))
	}
	return roll(0), roll(1), roll(2)
}

// blendForge 把名字決定的百分比與隨機抽出的百分比依 weight（名字的比重，0～100）混合，四捨五入後仍在範圍內。
func blendForge(named, random, weight int, q content.QualityRange) int {
	mixed := ((named-q.Min)*weight + (random-q.Min)*(100-weight) + 50) / 100
	return q.Min + mixed
}

// forge 鑄出一把名為 name 的武器；基礎值為 0 的屬性維持 0，特效與稀有度不受影響。
// 百分比由名字與日期（同一天同名固定）和每次鑄造的隨機混合而成，所以同名也不保證每次都鑄出好武器。
func (s *Characters) forge(itemID string, def content.Equipment, name, key string) Equipment {
	e := newEquipment(itemID, def)
	e.Name = name
	naming := s.content.Character.Forging.Naming
	q := naming.Percent
	attack, strength, agility := forgePercents(s.salt, s.today(), itemID, key, q)
	mix := func(named int) int { return blendForge(named, q.Min+s.rollN(q.Max-q.Min+1), naming.NameWeight, q) }
	e.AttackPct, e.StrengthPct, e.AgilityPct = mix(attack), mix(strength), mix(agility)
	e.Attack = content.ScaleStat(def.Attack, e.AttackPct)
	e.Strength = content.ScaleStat(def.Strength, e.StrengthPct)
	e.Agility = content.ScaleStat(def.Agility, e.AgilityPct)
	return e
}
