package combat

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// partBoss 是 HP 1000、無防禦的怪物：招式 claw 與 roar（權重相同，rng 0.5 時選 roar），
// 有一個 60 耐久、吃斬屬性的部位 claw_part，破壞後封鎖 roar 並削弱 claw。
// 攻擊者 a 的普通攻擊每下造成 30 點斬屬性傷害（rng 固定 0.5）。
func partBoss() Fighter {
	f := monster(move("claw", 0), move("roar", 0))
	f.Defense = 0
	f.Parts = []Part{{ID: "claw_part", Name: "前爪", MaxHP: 60, Types: []content.AttackType{content.Slash}, Seals: []string{"roar"}, Weaken: map[string]float64{"claw": 0.5}}}
	return f
}

func partHero() Fighter {
	f := bossHero()
	f.Defense = 0
	return f
}

func TestPartBreaksOnceAtDurability(t *testing.T) {
	b := newBattle(t, fixed(0.5), partHero(), partBoss())
	var broken []Event
	var after [][]PartState
	for range 40 {
		var cmds []Command
		if st := state(t, b, "a"); st.Phase == PhaseReady {
			cmds = append(cmds, attack("a", "m"))
		}
		events := b.Step(cmds...)
		broken = append(broken, ofKind(events, EventPartBroken)...)
		after = append(after, b.Parts("m"))
	}
	if len(broken) != 1 {
		t.Fatalf("部位破壞事件 = %d 次，want 1", len(broken))
	}
	if e := broken[0]; e.ActorID != "a" || e.TargetID != "m" || e.Part != "前爪" {
		t.Errorf("事件 = %+v", e)
	}
	got := b.Parts("m")[0]
	if !got.Broken || got.HP != 0 || got.MaxHP != 60 {
		t.Errorf("部位狀態 = %+v", got)
	}
	// 第 1 次命中 30 還沒破，第 2 次累積到 60 才破。
	firstBroken := slices.IndexFunc(after, func(p []PartState) bool { return p[0].Broken })
	if firstBroken < 0 || after[firstBroken][0].HP != 0 {
		t.Fatalf("沒有看到部位破壞：%v", after)
	}
	if mid := slices.IndexFunc(after, func(p []PartState) bool { return p[0].HP == 30 }); mid < 0 || mid >= firstBroken {
		t.Errorf("破壞前應先累積到 30：%v", after[:firstBroken+1])
	}
}

func TestPartOnlyTakesMatchingTypes(t *testing.T) {
	hero := partHero()
	hero.BasicAttack.Type = content.Pierce
	b := newBattle(t, fixed(0.5), hero, partBoss())
	for range 30 {
		var cmds []Command
		if state(t, b, "a").Phase == PhaseReady {
			cmds = append(cmds, attack("a", "m"))
		}
		b.Step(cmds...)
	}
	if p := b.Parts("m")[0]; p.Broken || p.HP != 60 {
		t.Errorf("屬性不符不應累積：%+v", p)
	}
}

func TestPartDamageUsesStrengthAndSkillMultiplier(t *testing.T) {
	// 部位耐久 100；單次命中傷害 = 20 + 力量 × 2，部位傷害再乘上加成。
	tests := []struct {
		name       string
		strength   int
		multiplier float64
		wantHP     int
	}{
		{"沒有加成", 5, 0, 100 - 30},
		{"力量超過基準 5 點、每點 10%", 10, 0, 100 - 60}, // 40 × 1.5
		{"招式倍率 2", 5, 2, 100 - 60},             // 30 × 2
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rules := testRules()
			rules.StrengthBaseline, rules.PartPerStrength = 5, 0.1
			hero := partHero()
			hero.Strength = tt.strength
			hero.BasicAttack.PartMultiplier = tt.multiplier
			boss := partBoss()
			boss.Parts[0].MaxHP = 100
			b := newAIBattle(t, rules, fixed(0.5), hero, boss)
			for range 6 { // 前搖 3 tick，第 4 tick 命中一次
				b.Step(attack("a", "m"))
			}
			if p := b.Parts("m")[0]; p.HP != tt.wantHP {
				t.Errorf("部位 HP = %d，want %d", p.HP, tt.wantHP)
			}

		})
	}
}

func TestBrokenPartSealsSkill(t *testing.T) {
	b := newBattle(t, fixed(0.5), partHero(), partBoss())
	var starts []string
	brokenAt := Tick(0)
	for range 120 {
		var cmds []Command
		if state(t, b, "a").Phase == PhaseReady {
			cmds = append(cmds, attack("a", "m"))
		}
		for _, e := range b.Step(cmds...) {
			switch {
			case e.Kind == EventPartBroken:
				brokenAt = e.Tick
			case e.Kind == EventActionStarted && e.ActorID == "m" && brokenAt > 0 && e.Tick > brokenAt:
				starts = append(starts, e.SkillID)
			}
		}
	}
	if brokenAt == 0 {
		t.Fatal("部位沒有破壞")
	}
	if len(starts) == 0 || slices.ContainsFunc(starts, func(s string) bool { return s != "claw" }) {
		t.Errorf("破壞後的出招 = %v，只應有 claw", starts)
	}
}

func TestBrokenPartWeakensSkill(t *testing.T) {
	// 怪物只有 claw：權重 1。倍率 1、攻擊 20、力量 5 → 30 − 防禦 4 = 26；削弱 0.5 → 15 − 4 = 11。
	boss := monster(move("claw", 0))
	boss.Parts = partBoss().Parts
	boss.Parts[0].Seals = nil
	hero := partHero()
	hero.Defense = 4
	hero.MaxHP = 10000
	b := newBattle(t, fixed(0.5), hero, boss)
	var hits []int
	for range 80 {
		var cmds []Command
		if state(t, b, "a").Phase == PhaseReady {
			cmds = append(cmds, attack("a", "m"))
		}
		for _, e := range b.Step(cmds...) {
			if e.Kind == EventHit && e.ActorID == "m" {
				hits = append(hits, e.Damage)
			}
		}
	}
	if len(hits) < 3 || hits[0] != 26 || hits[len(hits)-1] != 11 {
		t.Errorf("怪物命中 = %v，破壞前應為 26、破壞後 11", hits)
	}
}

func TestPartValidation(t *testing.T) {
	tests := []struct {
		name string
		edit func(f *Fighter)
		want string
	}{
		{"缺少 ID", func(f *Fighter) { f.Parts[0].ID = "" }, "缺少 ID"},
		{"耐久", func(f *Fighter) { f.Parts[0].MaxHP = 0 }, "耐久"},
		{"屬性", func(f *Fighter) { f.Parts[0].Types = nil }, "屬性"},
		{"封鎖不存在的招式", func(f *Fighter) { f.Parts[0].Seals = []string{"nope"} }, "封鎖的招式"},
		{"削弱不存在的招式", func(f *Fighter) { f.Parts[0].Weaken = map[string]float64{"nope": 0.5} }, "削弱的招式"},
		{"削弱倍率", func(f *Fighter) { f.Parts[0].Weaken = map[string]float64{"claw": 1} }, "削弱倍率"},
		{"部位重複", func(f *Fighter) { f.Parts = append(f.Parts, f.Parts[0]) }, "重複"},
		{"全封鎖", func(f *Fighter) { f.Parts[0].Seals = []string{"claw", "roar"} }, "沒有可用的招式"},
		{"非怪物", func(f *Fighter) { f.Moves = nil; f.BasicAttack = testFighter("x", "y").BasicAttack }, "AI"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := partBoss()
			tt.edit(&f)
			_, err := New(testRules(), []Fighter{partHero(), f}, fixed(0.5))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v，want 含 %q", err, tt.want)
			}
		})
	}
}

// summoner 是 HP 1000 的怪物，只會 call，每次召喚 2 隻 cub，名下最多 3 隻。
func summoner() Fighter {
	call := Skill{ID: "call", Telegraph: "長嚎", Attack: Attack{
		Type: content.Blunt, Multiplier: 1, Windup: 4, Recovery: 2, Area: true, Interruptible: true,
		SummonID: "cub", SummonCount: 2, SummonMax: 3,
	}}
	f := monster(call)
	cub := testFighter("", "monsters")
	cub.MaxHP, cub.Attack = 50, 10
	f.Summons = map[string]Fighter{"cub": cub}
	return f
}

func TestSummonAddsFightersUpToLimit(t *testing.T) {
	hero := partHero()
	hero.MaxHP = 100000
	hero.BasicAttack = Attack{} // 不還手
	hero.Skills = []Skill{{ID: "x", Attack: testFighter("a", "b").BasicAttack}}
	hero.BasicAttack = testFighter("a", "b").BasicAttack
	b := newBattle(t, fixed(0.5), hero, summoner())
	var summoned []Event
	for range 60 {
		summoned = append(summoned, ofKind(b.Step(), EventSummoned)...)
	}
	if len(summoned) != 3 {
		t.Fatalf("召喚事件 = %d，want 3（上限 3 隻）：%+v", len(summoned), summoned)
	}
	for i, e := range summoned {
		if e.ActorID != "m" || e.MonsterID != "cub" || e.TargetHP != 50 {
			t.Errorf("事件 %d = %+v", i, e)
		}
	}
	if got := []string{summoned[0].TargetID, summoned[1].TargetID, summoned[2].TargetID}; !slices.Equal(got, []string{"ms1", "ms2", "ms3"}) {
		t.Errorf("小怪 ID = %v", got)
	}
	f, ok := b.Fighter("ms1")
	if !ok || f.Team != "monsters" || f.MaxHP != 50 {
		t.Errorf("Fighter(ms1) = %+v, %v", f, ok)
	}
	if st := state(t, b, "ms1"); st.HP != 50 {
		t.Errorf("小怪狀態 = %+v", st)
	}
}

func TestInterruptedSummonDoesNotSummon(t *testing.T) {
	hero := partHero()
	hero.MaxHP = 100000
	b := newBattle(t, fixed(0.5), hero, summoner())
	// 第 1 tick 怪物開始前搖（判定在 tick 5）；hero 的普通攻擊 tick 4 命中，打斷前搖。
	var events []Event
	events = append(events, b.Step(attack("a", "m"))...)
	for range 5 {
		events = append(events, b.Step()...)
	}
	if len(ofKind(events, EventInterrupted)) == 0 {
		t.Fatalf("前搖應被打斷：%v", kinds(events))
	}
	if got := ofKind(events, EventSummoned); len(got) != 0 {
		t.Errorf("被打斷仍召喚了 %d 隻", len(got))
	}
}

func TestSummonedDieWithSummoner(t *testing.T) {
	hero := partHero()
	hero.MaxHP = 100000
	boss := summoner()
	boss.MaxHP = 400
	hero.Attack = 100
	b := newBattle(t, fixed(0.5), hero, boss)
	var all []Event
	for range 400 {
		var cmds []Command
		if st := state(t, b, "a"); st.Phase == PhaseReady {
			cmds = append(cmds, attack("a", "m"))
		}
		all = append(all, b.Step(cmds...)...)
		if _, ended := b.Outcome(); ended {
			break
		}
	}
	winner, ended := b.Outcome()
	if !ended || winner != "players" {
		t.Fatalf("結果 = %q, %v", winner, ended)
	}
	if len(ofKind(all, EventSummoned)) == 0 {
		t.Fatal("沒有召喚")
	}
	for _, id := range []string{"ms1", "ms2"} {
		if st, ok := b.State(id); ok && st.Phase != PhaseDefeated {
			t.Errorf("%s 在召喚者倒地後仍存活：%+v", id, st)
		}
		if b.Killer(id) != "" {
			t.Errorf("隨召喚者消失的 %s 不算被擊倒：%q", id, b.Killer(id))
		}
	}
}

func TestPriorityPrefersSummonedAdds(t *testing.T) {
	boss := &fighter{Fighter: Fighter{ID: "m", MaxHP: 100}, State: State{HP: 10, Phase: PhaseReady}}
	add := &fighter{Fighter: Fighter{ID: "ms1", MaxHP: 100}, State: State{HP: 100, Phase: PhaseReady}, summoner: "m"}
	if got := priority([]*fighter{boss, add}); got != add {
		t.Errorf("應先打小怪，got %s", got.ID)
	}
	boss.Phase = PhaseBroken
	if got := priority([]*fighter{boss, add}); got != boss {
		t.Errorf("破綻中的 BOSS 優先，got %s", got.ID)
	}
}

func TestSummonValidation(t *testing.T) {
	tests := []struct {
		name string
		edit func(f *Fighter)
		want string
	}{
		{"沒有範本", func(f *Fighter) { f.Summons = nil }, "沒有範本"},
		{"不是範圍", func(f *Fighter) { f.Skills[0].Attack.Area = false }, "範圍招式"},
		{"上限小於數量", func(f *Fighter) { f.Skills[0].Attack.SummonMax = 1 }, "上限"},
		{"範本再召喚", func(f *Fighter) {
			tpl := f.Summons["cub"]
			tpl.Summons = map[string]Fighter{"cub": {}}
			f.Summons["cub"] = tpl
		}, "不可再召喚"},
		{"範本無效", func(f *Fighter) {
			tpl := f.Summons["cub"]
			tpl.MaxHP = 0
			f.Summons["cub"] = tpl
		}, "被召喚的"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := summoner()
			tt.edit(&f)
			_, err := New(testRules(), []Fighter{partHero(), f}, fixed(0.5))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v，want 含 %q", err, tt.want)
			}
		})
	}
}

func TestBrokenPartSummonsOnce(t *testing.T) {
	// 部位 60 耐久，第 2 下斬擊打破；打擊不累積，也就不會召喚。
	tests := []struct {
		name string
		typ  content.AttackType
		want int
	}{
		{"斬打破部位召喚 1 隻", content.Slash, 1},
		{"打擊不累積", content.Blunt, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			boss := partBoss()
			boss.Parts[0].SummonID, boss.Parts[0].SummonCount, boss.Parts[0].SummonMax = "cub", 1, 1
			boss.Summons = summoner().Summons
			hero := partHero()
			hero.MaxHP = 100000
			hero.BasicAttack.Type = tt.typ
			b := newBattle(t, fixed(0.5), hero, boss)
			var all []Event
			for range 60 {
				var cmds []Command
				if state(t, b, "a").Phase == PhaseReady {
					cmds = append(cmds, attack("a", "m"))
				}
				all = append(all, b.Step(cmds...)...)
			}
			got := ofKind(all, EventSummoned)
			if len(got) != tt.want {
				t.Fatalf("召喚事件 = %d，want %d", len(got), tt.want)
			}
			if tt.want == 0 {
				return
			}
			if e := got[0]; e.ActorID != "m" || e.TargetID != "ms1" || e.MonsterID != "cub" || e.TargetHP != 50 || e.Part != "前爪" {
				t.Errorf("事件 = %+v", e)
			}
			// 與破壞部位同一個 tick 召喚。
			if broken := ofKind(all, EventPartBroken); len(broken) != 1 || broken[0].Tick != got[0].Tick {
				t.Errorf("部位破壞 = %+v，召喚 tick = %d", broken, got[0].Tick)
			}
		})
	}
}

func TestPartSummonValidation(t *testing.T) {
	tests := []struct {
		name string
		edit func(f *Fighter)
		want string
	}{
		{"沒有範本", func(f *Fighter) { f.Summons = nil }, "沒有範本"},
		{"上限小於數量", func(f *Fighter) { f.Parts[0].SummonMax = 0 }, "上限"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := partBoss()
			f.Parts[0].SummonID, f.Parts[0].SummonCount, f.Parts[0].SummonMax = "cub", 1, 1
			f.Summons = summoner().Summons
			tt.edit(&f)
			_, err := New(testRules(), []Fighter{partHero(), f}, fixed(0.5))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v，want 含 %q", err, tt.want)
			}
		})
	}
}

func TestFlowerFruitFromProjectContent(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	def := c.Monsters["rock_beetle"]
	f, err := MonsterFromContent(def, c.Skills, "m", "monsters")
	if err != nil {
		t.Fatal(err)
	}
	if err := SummonsFromContent(&f, def, c); err != nil {
		t.Fatal(err)
	}
	fruit := f.Parts[0]
	if fruit.MaxHP != 240 || fruit.SummonID != "flower_seedling" || slices.Contains(fruit.Types, content.Blunt) {
		t.Errorf("果實 = %+v", fruit)
	}
	if d := def.Parts[0].Drops; len(d) != 1 || d[0].ItemID != "beetle_shell" || d[0].Chance != 1 {
		t.Errorf("果實掉落 = %+v", d)
	}
	young := f.Summons["flower_seedling"]
	if young.MaxHP != 90 || young.Attack != 6 || young.Defense != 2 || len(young.Parts) != 0 ||
		!slices.Equal(young.Weaknesses, []content.AttackType{content.Blunt}) {
		t.Errorf("幼株 = %+v", young)
	}
	if r := c.Monsters["flower_seedling"]; r.Rewards != (content.Rewards{}) || len(r.Drops) != 0 {
		t.Errorf("幼株不應有獎勵：%+v", r)
	}
	if _, err := New(RulesFromContent(c.Rules), []Fighter{partHero(), f}, fixed(0.5)); err != nil {
		t.Errorf("噬人花苞應能進場：%v", err)
	}
}

func TestLastHitEventNamesKiller(t *testing.T) {
	boss := monster(move("claw", 0))
	boss.MaxHP, boss.LastHit = 60, true
	hero := partHero()
	other := partHero()
	other.ID = "b"
	b := newBattle(t, fixed(0.5), hero, other, boss)
	var all []Event
	// a 先出手；b 晚一個 tick 出手，所以第二下命中的是 b。
	all = append(all, b.Step(attack("a", "m"))...)
	for range 12 {
		var cmds []Command
		if state(t, b, "b").Phase == PhaseReady {
			cmds = append(cmds, attack("b", "m"))
		}
		all = append(all, b.Step(cmds...)...)
	}
	last := ofKind(all, EventLastHit)
	if len(last) != 1 || last[0].TargetID != "m" {
		t.Fatalf("最後一擊事件 = %+v", last)
	}
	if got := b.Killer("m"); got == "" || got != last[0].ActorID {
		t.Errorf("Killer = %q，事件擊倒者 = %q", got, last[0].ActorID)
	}
	if i := slices.IndexFunc(all, func(e Event) bool { return e.Kind == EventDefeated }); i < 0 || all[i+1].Kind != EventLastHit {
		t.Errorf("最後一擊事件應緊接在倒地事件之後：%v", kinds(all))
	}
}

func TestLastHitOnlyWhenConfigured(t *testing.T) {
	boss := monster(move("claw", 0))
	boss.MaxHP = 30
	b := newBattle(t, fixed(0.5), partHero(), boss)
	var all []Event
	for range 10 {
		var cmds []Command
		if state(t, b, "a").Phase == PhaseReady {
			cmds = append(cmds, attack("a", "m"))
		}
		all = append(all, b.Step(cmds...)...)
	}
	if len(ofKind(all, EventDefeated)) != 1 || len(ofKind(all, EventLastHit)) != 0 {
		t.Errorf("事件 = %v", kinds(all))
	}
	if b.Killer("m") != "a" || b.Killer("unknown") != "" {
		t.Errorf("Killer = %q", b.Killer("m"))
	}
}

func TestScaleForPartyScalesPartsAndSummons(t *testing.T) {
	f := summoner()
	f.Parts = partBoss().Parts
	got := ScaleForParty(f, content.PartyScaling{HPPerMember: 1}, 4)
	if got.Parts[0].MaxHP != 240 || f.Parts[0].MaxHP != 60 {
		t.Errorf("部位耐久 = %d（原本 %d），want 240", got.Parts[0].MaxHP, f.Parts[0].MaxHP)
	}
	if got.Summons["cub"].MaxHP != 200 || f.Summons["cub"].MaxHP != 50 {
		t.Errorf("小怪 HP = %d（原本 %d），want 200", got.Summons["cub"].MaxHP, f.Summons["cub"].MaxHP)
	}
}

func TestPartsAndSummonsFromProjectContent(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	def := c.Monsters["fang_king"]
	f, err := MonsterFromContent(def, c.Skills, "m", "monsters")
	if err != nil {
		t.Fatal(err)
	}
	if err := SummonsFromContent(&f, def, c); err != nil {
		t.Fatal(err)
	}
	if len(f.Parts) != 2 || !f.LastHit || f.Summons["fang_cub"].MaxHP == 0 {
		t.Fatalf("Parts=%d LastHit=%v Summons=%v", len(f.Parts), f.LastHit, f.Summons)
	}
	claw := f.Parts[0]
	if claw.ID != "left_claw" || !slices.Contains(claw.Seals, "frenzied_claws") {
		t.Errorf("左前爪 = %+v", claw)
	}
	if w := f.Parts[1].Weaken["king_pounce"]; w != 0.6 {
		t.Errorf("獠牙削弱 = %v", w)
	}
	if _, err := New(RulesFromContent(c.Rules), []Fighter{partHero(), f}, fixed(0.5)); err != nil {
		t.Errorf("專案的 BOSS 應能進場：%v", err)
	}

	// 沒有被召喚的怪物時回報錯誤。
	delete(c.Monsters, "fang_cub")
	if err := SummonsFromContent(&Fighter{Team: "monsters"}, def, c); err == nil {
		t.Error("找不到召喚的怪物應回報錯誤")
	}
}
