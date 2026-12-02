package combat

import "testing"

// 飾品的自動迴避加成加在基礎機率上，同樣受機率上限限制；基礎機率為 0 的武器不受影響。
func TestChooseDefenseDodgeBonus(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Fighter)
		rolls  sequence
		want   CommandKind
		used   int
	}{
		{"加成後剛好成功", func(f *Fighter) { f.Auto.DodgeBonus = 0.1 }, sequence{0.9, 0.34}, CommandDodge, 2},
		{"加成後剛好失敗", func(f *Fighter) { f.Auto.DodgeBonus = 0.1 }, sequence{0.9, 0.35, 0.9}, "", 3},
		{"沒有加成時同一個亂數失敗", func(f *Fighter) {}, sequence{0.9, 0.34, 0.9}, "", 3},
		{"超過上限只算上限", func(f *Fighter) { f.Auto.DodgeBonus = 0.9 }, sequence{0.9, 0.74}, CommandDodge, 2},
		{"上限之外失敗", func(f *Fighter) { f.Auto.DodgeBonus = 0.9 }, sequence{0.9, 0.75, 0.9}, "", 3},
		{"基礎機率為 0 不受加成", func(f *Fighter) { f.Auto = &Auto{Mode: ModeAttack, DodgeBonus: 0.5} }, nil, "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := hero("a", ModeAttack, 0.35, 0.25, 0.5)
			tt.change(&f)
			rolls := append(sequence(nil), tt.rolls...)
			b := autoBattle(t, &rolls, f, hero("b", ModeAttack), foe("m", 10))
			kind, _, ok := b.chooseDefense(b.byID["a"], Attack{})
			if kind != tt.want || ok != (tt.want != "") {
				t.Errorf("防禦 = %q %v，want %q", kind, ok, tt.want)
			}
			if used := len(tt.rolls) - len(rolls); used != tt.used {
				t.Errorf("取用亂數 %d 個，want %d", used, tt.used)
			}
		})
	}
}

// 回復量以每 10 tick 為單位：閒置 5 加上飾品 5，每個 tick 回 1 點。
func TestSPRegenBonus(t *testing.T) {
	rules := testRules()
	rules.SPRegenIdle, rules.SPRegenBusy = 5, 0
	empty := func(id string, bonus int) Fighter {
		f := testFighter(id, "players")
		f.SPRegenBonus = bonus
		f.Carry = &Vitals{HP: 100, SP: 0}
		return f
	}
	busy := empty("busy", 10)
	busy.BasicAttack.Windup = 30
	foe := testFighter("m", "monsters")
	b, err := New(rules, []Fighter{empty("plain", 0), empty("boosted", 5), busy, foe}, fixed(0.5))
	if err != nil {
		t.Fatal(err)
	}
	run(b, 10, map[Tick][]Command{1: {attack("busy", "m")}})
	for id, want := range map[string]int{"plain": 5, "boosted": 10} {
		if got := state(t, b, id).SP; got != want {
			t.Errorf("%s 的 SP = %d，want %d", id, got, want)
		}
	}
	// 行動中的回復率是 0，只靠飾品加成。
	if got := state(t, b, "busy").SP; got < 8 || got > 10 {
		t.Errorf("行動中的 SP = %d，飾品加成應讓它每 tick 回 1 點", got)
	}
}

// 招架成功後，到 tick+Duration 為止的判定傷害提高；之後恢復原樣。
func TestParryBoostWindow(t *testing.T) {
	const plain, boosted = 26, 41 // 20 + 5*2 = 30，倍率 1／1.5，扣防禦 4
	tests := []struct {
		name  string
		boost *ParryBoost
		at    Tick // 招架者下攻擊指令的 tick，判定在 at+3
		want  int
	}{
		{"沒有飾品", nil, 9, plain},
		{"提升期間內", &ParryBoost{Ratio: 0.5, Duration: 10}, 9, boosted},
		{"最後一個有效 tick", &ParryBoost{Ratio: 0.5, Duration: 10}, 10, boosted},
		{"過期的第一個 tick", &ParryBoost{Ratio: 0.5, Duration: 10}, 11, plain},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := defender("a")
			a.ParryBoost = tt.boost
			m := testFighter("m", "monsters")
			m.Skills = []Skill{testSkill()} // tick 3 判定，被 a 招架
			b := newBattle(t, fixed(0.5), a, m)
			events := run(b, tt.at+3, map[Tick][]Command{
				1:     {use("m", "s", "a"), defend("a", CommandParry)},
				tt.at: {attack("a", "m")},
			})
			var got int
			for _, e := range events[tt.at+3] {
				if e.Kind == EventHit && e.ActorID == "a" {
					got = e.Damage
				}
			}
			if got != tt.want {
				t.Errorf("tick %d 的傷害 = %d，want %d", tt.at+3, got, tt.want)
			}
		})
	}
}

func TestParryBoostNeedsParry(t *testing.T) {
	a := defender("a")
	a.ParryBoost = &ParryBoost{Ratio: 0.5, Duration: 10}
	m := testFighter("m", "monsters")
	b := newBattle(t, fixed(0.5), a, m)
	events := run(b, 4, map[Tick][]Command{1: {attack("a", "m")}})
	for _, e := range events[4] {
		if e.Kind == EventHit && e.Damage != 26 {
			t.Errorf("沒招架過的傷害 = %d，want 26", e.Damage)
		}
	}
}

func TestEffectValidation(t *testing.T) {
	tests := []struct {
		name   string
		change func(*Fighter)
	}{
		{"SP 回復加成為負", func(f *Fighter) { f.SPRegenBonus = -1 }},
		{"提升比例為 0", func(f *Fighter) { f.ParryBoost = &ParryBoost{Duration: 5} }},
		{"持續時間為 0", func(f *Fighter) { f.ParryBoost = &ParryBoost{Ratio: 0.2} }},
		{"迴避加成超過 1", func(f *Fighter) { f.Auto.DodgeBonus = 1.1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := hero("a", ModeAttack, 0.35, 0.25, 0.5)
			tt.change(&f)
			if _, err := New(autoRules(), []Fighter{f, foe("m", 10)}, fixed(0.5)); err == nil {
				t.Error("應該拒絕")
			}
		})
	}
}
