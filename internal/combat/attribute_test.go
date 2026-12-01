package combat

import (
	"os"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestAttributeEffects(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	w := c.Weapons["great_axe"] // 普通攻擊前搖與硬直 7，第一招 10、10
	tests := []struct {
		name              string
		strength, agility int
		windup, recovery  Tick
		skillWindup       Tick
		critical          float64
		breakBonus        Tick
	}{
		{"基準值沒有加成", 4, 10, 7, 7, 10, 0, 0},
		{"低於基準值不扣", 0, 0, 7, 7, 10, 0, 0},
		{"力量差一點未滿一個 tick", 5, 10, 7, 7, 10, 0, 0},
		{"成長", 14, 30, 6, 6, 9, 0.06, 5},
		{"上限", 1000, 1000, 5, 5, 7, 0.3, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := CharacterFromContent(Fighter{Strength: tt.strength}, w, c.Skills, c.Rules, ModeAttack, tt.agility)
			if err != nil {
				t.Fatal(err)
			}
			if f.BasicAttack.Windup != tt.windup || f.BasicAttack.Recovery != tt.recovery ||
				f.Skills[0].Attack.Windup != tt.skillWindup || f.BreakBonus != tt.breakBonus ||
				f.CriticalBonus < tt.critical-1e-9 || f.CriticalBonus > tt.critical+1e-9 {
				t.Errorf("攻擊 %+v，劍技 %+v，暴擊 %v，破綻 %d", f.BasicAttack, f.Skills[0].Attack, f.CriticalBonus, f.BreakBonus)
			}
		})
	}
}

func TestBreakBonusExtendsBreak(t *testing.T) {
	a := defender("a")
	a.BreakBonus = 7
	b := newBattle(t, fixed(0.5), a, striker("m", 2))
	run(b, 3, map[Tick][]Command{1: {attack("m", "a"), defend("a", CommandParry)}})
	if st := state(t, b, "m"); st.Phase != PhaseBroken || st.PhaseEnd != 3+30+7 {
		t.Errorf("攻擊者狀態 = %+v", st)
	}
}

func TestCriticalBonus(t *testing.T) {
	// 亂數 0.15 高於基礎暴擊率 0.1，加上 0.06 後暴擊。
	for bonus, want := range map[float64]bool{0: false, 0.06: true} {
		a := testFighter("a", "players")
		a.CriticalBonus = bonus
		a.BasicAttack.Windup = 1
		b := newBattle(t, fixed(0.15), a, testFighter("m", "monsters"))
		events := run(b, 2, map[Tick][]Command{1: {attack("a", "m")}})
		critical, hit := false, false
		for _, e := range events[2] {
			if e.Kind == EventHit {
				hit, critical = true, e.Critical
			}
		}
		if !hit || critical != want {
			t.Errorf("加成 %v：命中 %v、暴擊 %v，want %v", bonus, hit, critical, want)
		}
	}
}
