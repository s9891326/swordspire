package narrate

import (
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/s9891326/swordspire/internal/combat"
	"github.com/s9891326/swordspire/internal/content"
)

func projectContent(t *testing.T) *content.Content {
	t.Helper()
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func testActors() map[string]Actor {
	return map[string]Actor{
		"a": {Name: "阿凱", Team: "players", MaxHP: 300, BasicMotion: "橫劍斬出"},
		"w": {Name: "灰脊狼", Team: "monsters", MaxHP: 180},
	}
}

func TestNarrateEvents(t *testing.T) {
	c := projectContent(t)
	tests := []struct {
		name     string
		event    combat.Event
		category Category
		want     string // 簡潔風格的文字，空字串表示不產生文字
	}{
		{"預兆", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandSkill, ActorID: "w", TargetID: "a", SkillID: "pounce_bite", Telegraph: "灰脊狼後腿蓄力"},
			Warning, "⚠ 灰脊狼 → 阿凱｜撲咬 蓄力中"},
		{"範圍預兆", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandSkill, ActorID: "w", SkillID: "sweeping_claw", Telegraph: "抬起前爪"},
			Warning, "⚠ 灰脊狼 → 全體｜橫掃爪 蓄力中"},
		{"出招", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandBasicAttack, ActorID: "a", TargetID: "w"},
			Ally, "⚔ 阿凱 → 灰脊狼｜普攻"},
		{"舉盾", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandBlock, ActorID: "a"},
			Ally, "🛡 阿凱 舉起格擋"},
		{"招架起手", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandParry, ActorID: "a"}, "", ""},
		{"迴避起手", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandDodge, ActorID: "a"}, "", ""},
		{"可行動", combat.Event{Kind: combat.EventReady, ActorID: "a"}, "", ""},
		{"拒絕", combat.Event{Kind: combat.EventCommandRejected, ActorID: "a"}, "", ""},
		{"命中", combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w", SkillID: "crescent_slash", Damage: 31, TargetHP: 27},
			Ally, "⚔ 阿凱 斜月斬 → 灰脊狼｜31｜HP 27/180"},
		{"暴擊弱點", combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w", Damage: 44, TargetHP: 0, Critical: true, Weakness: true},
			Ally, "⚔ 阿凱 普攻 → 灰脊狼｜44（暴擊）（弱點）｜HP 0/180"},
		{"格擋減傷", combat.Event{Kind: combat.EventHit, ActorID: "w", TargetID: "a", SkillID: "sweeping_claw", Damage: 5, TargetHP: 295, Blocked: true},
			Enemy, "🛡 灰脊狼 橫掃爪 → 阿凱｜5・格擋｜HP 295/300"},
		{"落空", combat.Event{Kind: combat.EventMissed, ActorID: "a", TargetID: "w"}, Ally, "⚔ 阿凱 普攻 → 灰脊狼｜落空"},
		{"範圍落空", combat.Event{Kind: combat.EventMissed, ActorID: "w", SkillID: "sweeping_claw"}, Enemy, "⚔ 灰脊狼 橫掃爪｜落空"},
		{"迴避", combat.Event{Kind: combat.EventDodged, ActorID: "w", TargetID: "a", SkillID: "pounce_bite"},
			Ally, "🛡 阿凱 迴避成功｜灰脊狼 撲咬"},
		{"招架", combat.Event{Kind: combat.EventParried, ActorID: "w", TargetID: "a", SkillID: "sweeping_claw"},
			Ally, "🛡 阿凱 招架成功｜灰脊狼 橫掃爪"},
		{"敵方破綻", combat.Event{Kind: combat.EventBroken, ActorID: "w", TargetID: "a"}, Enemy, "⚠ 灰脊狼 破綻"},
		{"打斷", combat.Event{Kind: combat.EventInterrupted, ActorID: "w", TargetID: "a", SkillID: "pounce_bite"},
			Ally, "⚔ 阿凱 打斷 → 灰脊狼 撲咬"},
		{"解除格擋", combat.Event{Kind: combat.EventGuardReleased, ActorID: "a"}, Ally, "🛡 阿凱 解除格擋"},
		{"破防", combat.Event{Kind: combat.EventGuardBroken, ActorID: "a"}, Warning, "⚠ 阿凱 破防"},
		{"我方倒地", combat.Event{Kind: combat.EventDefeated, ActorID: "a"}, Warning, "⚠ 阿凱 倒地"},
		{"起身", combat.Event{Kind: combat.EventRevived, ActorID: "a", TargetHP: 90}, System, "◆ 阿凱 起身｜HP 90/300"},
		{"改模式", combat.Event{Kind: combat.EventModeChanged, ActorID: "a", Mode: combat.ModeAttack}, System, "◆ 阿凱 → 自動戰鬥"},
		{"階段轉換", combat.Event{Kind: combat.EventPhaseChanged, ActorID: "w", Phase: 2, Line: "仰天長嚎"}, Warning, "◆ 灰脊狼 階段轉換｜仰天長嚎"},
		{"狂暴", combat.Event{Kind: combat.EventEnraged, ActorID: "w", Line: "雙眼赤紅"}, Warning, "◆ 灰脊狼 狂暴｜雙眼赤紅"},
		{"過關", combat.Event{Kind: combat.EventBattleEnded, Team: "players"}, System, "◆ 過關"},
		{"全滅", combat.Event{Kind: combat.EventBattleEnded, Team: "monsters"}, System, "◆ 全滅"},
		{"同歸於盡", combat.Event{Kind: combat.EventBattleEnded}, System, "◆ 全滅"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := []combat.Event{tt.event}
			brief := New(c, content.StyleBrief, "players", testActors()).Narrate(events)
			mixed := New(c, content.StyleMixed, "players", testActors()).Narrate(events)
			if tt.want == "" {
				if brief != nil || mixed != nil {
					t.Fatalf("不應產生文字：%v %v", brief, mixed)
				}
				return
			}
			if len(brief) != 1 || len(mixed) != 1 {
				t.Fatalf("行數 = %d、%d", len(brief), len(mixed))
			}
			if got := brief[0]; got.Text != tt.want || got.Category != tt.category || got.Seq != 1 {
				t.Errorf("簡潔 = %+v，預期 %q（%s）", got, tt.want, tt.category)
			}
			if got := mixed[0]; got.Category != tt.category || strings.ContainsAny(got.Text, "{}") {
				t.Errorf("混合 = %+v", got)
			}
		})
	}
}

// 相同事件連續出現時，混合風格輪用句型。
func TestMixedVariants(t *testing.T) {
	c := projectContent(t)
	e := combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w", Damage: 10, TargetHP: 5}
	events := slices.Repeat([]combat.Event{e}, 7)
	lines := New(c, content.StyleMixed, "players", testActors()).Narrate(events)
	for i := 1; i < len(lines); i++ {
		if lines[i].Text == lines[i-1].Text {
			t.Errorf("第 %d 行重複句型：%q", i+1, lines[i].Text)
		}
	}

	// 分批轉換與一次轉換相同。
	n := New(c, content.StyleMixed, "players", testActors())
	var batched []Line
	for _, e := range events {
		batched = append(batched, n.Narrate([]combat.Event{e})...)
	}
	if !reflect.DeepEqual(batched, lines) {
		t.Errorf("分批結果不同：%v", batched)
	}
}

func TestStyleFallback(t *testing.T) {
	c := projectContent(t)
	c.Styles["partial"] = content.Style{ID: "partial", Templates: map[string][]string{"victory": {"贏了"}}}
	events := []combat.Event{{Kind: combat.EventBattleEnded, Team: "players"}, {Kind: combat.EventDefeated, ActorID: "a"}}
	got := New(c, "partial", "players", testActors()).Narrate(events)
	mixed := New(c, content.StyleMixed, "players", testActors()).Narrate(events)
	if got[0].Text != "贏了" || !reflect.DeepEqual(got[1], mixed[1]) {
		t.Errorf("got = %+v", got)
	}
}

// 以專案內容跑完整場戰鬥，兩種風格的行順序、分類與數值一致。
func TestProjectBattleReport(t *testing.T) {
	c := projectContent(t)
	for weapon, w := range c.Weapons {
		for seed := range uint64(20) {
			events, actors := fight(t, c, w, seed)
			mixed := New(c, content.StyleMixed, "players", actors).Narrate(events)
			brief := New(c, content.StyleBrief, "players", actors).Narrate(events)
			if len(mixed) != len(brief) || len(mixed) == 0 {
				t.Fatalf("%s 種子 %d：行數 %d、%d", weapon, seed, len(mixed), len(brief))
			}
			for i, m := range mixed {
				b := brief[i]
				if m.Seq != b.Seq || m.Tick != b.Tick || m.Category != b.Category {
					t.Fatalf("%s 種子 %d：%+v 與 %+v 不一致", weapon, seed, m, b)
				}
				if strings.ContainsAny(m.Text+b.Text, "{}") || m.Text == "" || b.Text == "" {
					t.Fatalf("%s 種子 %d：文字有誤 %q、%q", weapon, seed, m.Text, b.Text)
				}
				e := events[m.Seq-1]
				if e.Kind == combat.EventHit {
					for _, text := range []string{m.Text, b.Text} {
						if !strings.Contains(text, actors[e.ActorID].Name) || !strings.Contains(text, actors[e.TargetID].Name) {
							t.Fatalf("命中行缺少名稱：%q", text)
						}
					}
				}
			}
			if !reflect.DeepEqual(mixed, New(c, content.StyleMixed, "players", actors).Narrate(events)) {
				t.Fatalf("%s 種子 %d：重播文字不同", weapon, seed)
			}
			if last := events[len(events)-1]; last.Kind != combat.EventBattleEnded {
				t.Fatalf("%s 種子 %d：最後事件 %+v", weapon, seed, last)
			}
		}
	}
}

func fight(t *testing.T, c *content.Content, w content.Weapon, seed uint64) ([]combat.Event, map[string]Actor) {
	t.Helper()
	rules := combat.RulesFromContent(c.Rules)
	rules.CriticalChance, rules.CriticalMultiplier, rules.WeaknessMultiplier = 0.1, 1.5, 1.3
	rules.VarianceMin, rules.VarianceMax = 0.95, 1.05

	base := combat.Fighter{ID: "a", Team: "players", MaxHP: 300, MaxSP: 100, Attack: 20, Strength: 5, Defense: 5}
	hero, err := combat.CharacterFromContent(base, w, c.Skills, c.Rules, combat.ModeAttack, 10)
	if err != nil {
		t.Fatal(err)
	}
	fighters := []combat.Fighter{hero}
	actors := map[string]Actor{"a": {Name: "阿凱", Team: "players", MaxHP: 300, BasicMotion: w.BasicAttack.Motion}}
	wolf := c.Monsters["gray_wolf"]
	for _, id := range []string{"甲", "乙"} {
		f, err := combat.MonsterFromContent(wolf, c.Skills, id, "monsters")
		if err != nil {
			t.Fatal(err)
		}
		fighters = append(fighters, f)
		actors[id] = Actor{Name: wolf.Name + id, Team: "monsters", MaxHP: wolf.Stats.HP}
	}
	b, err := combat.New(rules, fighters, rand.New(rand.NewPCG(seed, 1)))
	if err != nil {
		t.Fatal(err)
	}
	var events []combat.Event
	for b.Tick() < 6000 {
		events = append(events, b.Step()...)
		if _, ended := b.Outcome(); ended {
			return events, actors
		}
	}
	t.Fatalf("%s 種子 %d：6000 tick 內沒有分出勝負", w.ID, seed)
	return nil, nil
}

func TestItemLines(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	actors := map[string]Actor{
		"p1": {Name: "小雪", Team: "players", MaxHP: 200},
		"p2": {Name: "阿岳", Team: "players", MaxHP: 150},
	}
	events := []combat.Event{
		{Kind: combat.EventActionStarted, Command: combat.CommandItem, ActorID: "p1", TargetID: "p2", ItemID: "revive_crystal", ImpactTick: 15},
		{Kind: combat.EventItemUsed, Command: combat.CommandItem, ActorID: "p1", TargetID: "p2", ItemID: "revive_crystal", Healed: 45, TargetHP: 45},
		{Kind: combat.EventItemUsed, Command: combat.CommandItem, ActorID: "p1", TargetID: "p1", ItemID: "healing_potion", Healed: 80, TargetHP: 120},
		{Kind: combat.EventInterrupted, Command: combat.CommandItem, ActorID: "p1", TargetID: "p2", ItemID: "healing_potion"},
	}
	for _, style := range []string{content.StyleMixed, content.StyleBrief} {
		lines := New(c, style, "players", actors).Narrate(events)
		if len(lines) != len(events) {
			t.Fatalf("%s 行數 = %d", style, len(lines))
		}
		for i, want := range [][]string{{"復活水晶", "阿岳"}, {"復活水晶", "45/150"}, {"回復藥水", "+80", "120/200"}, {"回復藥水"}} {
			for _, w := range want {
				if !strings.Contains(lines[i].Text, w) {
					t.Errorf("%s 第 %d 行 %q 缺少 %q", style, i, lines[i].Text, w)
				}
			}
			if strings.Contains(lines[i].Text, "{") {
				t.Errorf("未代換：%q", lines[i].Text)
			}
		}
	}
}

// 標記與傷害數字位置供畫面篩選重點與加強樣式，各風格一致。
func TestLineTagsAndDamage(t *testing.T) {
	c := projectContent(t)
	tests := []struct {
		name   string
		event  combat.Event
		tags   []Tag
		damage string // 依傷害位置切出的文字
	}{
		{"預兆", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandSkill, ActorID: "w", TargetID: "a", SkillID: "pounce_bite", Telegraph: "後腿蓄力"}, []Tag{TagTelegraph}, ""},
		{"一般出招", combat.Event{Kind: combat.EventActionStarted, Command: combat.CommandBasicAttack, ActorID: "a", TargetID: "w"}, nil, ""},
		{"一般命中", combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w", Damage: 31, TargetHP: 31}, nil, "31"},
		{"暴擊切換", combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w", Damage: 44, Critical: true, Switch: true}, []Tag{TagCritical, TagSwitch}, "44"},
		{"招架", combat.Event{Kind: combat.EventParried, ActorID: "w", TargetID: "a", SkillID: "sweeping_claw"}, []Tag{TagParry}, ""},
		{"迴避", combat.Event{Kind: combat.EventDodged, ActorID: "w", TargetID: "a", SkillID: "pounce_bite"}, []Tag{TagDodge}, ""},
		{"打斷", combat.Event{Kind: combat.EventInterrupted, ActorID: "w", TargetID: "a", SkillID: "pounce_bite"}, []Tag{TagInterrupt}, ""},
		{"破綻", combat.Event{Kind: combat.EventBroken, ActorID: "w", TargetID: "a"}, []Tag{TagBroken}, ""},
		{"破防", combat.Event{Kind: combat.EventGuardBroken, ActorID: "a"}, []Tag{TagBroken}, ""},
		{"切換", combat.Event{Kind: combat.EventSwitched, ActorID: "a", TargetID: "w"}, []Tag{TagSwitch}, ""},
		{"倒地", combat.Event{Kind: combat.EventDefeated, ActorID: "a"}, []Tag{TagDefeated}, ""},
		{"起身", combat.Event{Kind: combat.EventRevived, ActorID: "a", TargetHP: 90}, []Tag{TagRevived}, ""},
		{"階段轉換", combat.Event{Kind: combat.EventPhaseChanged, ActorID: "w", Phase: 2, Line: "長嚎"}, []Tag{TagPhase}, ""},
		{"狂暴", combat.Event{Kind: combat.EventEnraged, ActorID: "w", Line: "赤紅"}, []Tag{TagEnrage}, ""},
		{"新的一關", combat.Event{Kind: combat.EventStageStarted, Floor: 2}, []Tag{TagStage}, ""},
		{"過關", combat.Event{Kind: combat.EventBattleEnded, Team: "players"}, []Tag{TagClear}, ""},
		{"全滅", combat.Event{Kind: combat.EventBattleEnded, Team: "monsters"}, []Tag{TagWipe}, ""},
	}
	for _, tt := range tests {
		for _, style := range []string{content.StyleBrief, content.StyleMixed, "novel", "live"} {
			t.Run(tt.name+"/"+style, func(t *testing.T) {
				lines := New(c, style, "players", testActors()).Narrate([]combat.Event{tt.event})
				if len(lines) != 1 {
					t.Fatalf("行數 = %d", len(lines))
				}
				got := lines[0]
				if !slices.Equal(got.Tags, tt.tags) {
					t.Errorf("標記 = %v，預期 %v", got.Tags, tt.tags)
				}
				units := utf16.Encode([]rune(got.Text))
				if cut := string(utf16.Decode(units[got.DamageAt : got.DamageAt+got.DamageLen])); cut != tt.damage {
					t.Errorf("傷害位置 = %q，預期 %q（%s）", cut, tt.damage, got.Text)
				}
			})
		}
	}
}

// 四種風格的招式行都要帶招式標記，位置切出來正好是招式名稱。
func TestMoveMarks(t *testing.T) {
	c := projectContent(t)
	actors := testActors()
	hero := actors["a"]
	hero.BasicMove = BasicMoveID("sword_shield")
	actors["a"] = hero
	skill := combat.Event{ActorID: "w", TargetID: "a", SkillID: "pounce_bite", Damage: 3, TargetHP: 297}
	with := func(kind combat.EventKind, telegraph string, combo bool) combat.Event {
		e := skill
		e.Kind, e.Command, e.Telegraph, e.Combo = kind, combat.CommandSkill, telegraph, combo
		return e
	}
	events := []combat.Event{
		with(combat.EventActionStarted, "", false), with(combat.EventActionStarted, "蓄力", false),
		with(combat.EventActionStarted, "", true), with(combat.EventHit, "", false),
		with(combat.EventMissed, "", false), with(combat.EventDodged, "", false),
		with(combat.EventParried, "", false), with(combat.EventInterrupted, "", false),
		{Kind: combat.EventHit, ActorID: "a", TargetID: "w", Damage: 9},
		{Kind: combat.EventItemUsed, ActorID: "a", TargetID: "a", ItemID: "healing_potion"},
		{Kind: combat.EventDefeated, ActorID: "a"},
	}
	for _, style := range []string{"brief", "mixed", "novel", "live"} {
		t.Run(style, func(t *testing.T) {
			n := New(c, style, "players", actors)
			// 重複幾輪，讓輪用的每個句型都出現。
			for range 4 {
				for i, e := range events {
					for _, line := range n.Narrate([]combat.Event{e}) {
						wantID, name := "pounce_bite", "撲咬"
						if i == 8 {
							wantID, name = hero.BasicMove, c.Template(style, "label_basic_attack", 0)
						}
						if i > 8 {
							wantID = ""
						}
						if line.MoveID != wantID || (wantID != "" && len(line.MoveAt) == 0) {
							// 有些句型只寫動作描述；招式行至少要有一處招名。
							t.Errorf("事件 %d %q：MoveID = %q、位置 %v", i, line.Text, line.MoveID, line.MoveAt)
							continue
						}
						units := utf16.Encode([]rune(line.Text))
						for _, at := range line.MoveAt {
							if got := string(utf16.Decode(units[at : at+line.MoveLen])); got != name {
								t.Errorf("%q 位置 %d = %q，want %q", line.Text, at, got, name)
							}
						}
					}
				}
			}
		})
	}
}

// 卡片效果只看事件欄位：顯示在受到效果的參戰者上，數值是傷害或回復量。
func TestLineEffect(t *testing.T) {
	c := projectContent(t)
	tests := []struct {
		name  string
		event combat.Event
		want  *Effect
	}{
		{"一般命中", combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w", Damage: 31, TargetHP: 31}, &Effect{TargetID: "w", Kind: EffectDamage, Amount: 31}},
		{"暴擊優先於格擋", combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w", Damage: 44, Critical: true, Blocked: true}, &Effect{TargetID: "w", Kind: EffectCritical, Amount: 44}},
		{"格擋", combat.Event{Kind: combat.EventHit, ActorID: "w", TargetID: "a", Damage: 5, Blocked: true}, &Effect{TargetID: "a", Kind: EffectBlocked, Amount: 5}},
		{"招架顯示在招架者", combat.Event{Kind: combat.EventParried, ActorID: "w", TargetID: "a", SkillID: "sweeping_claw"}, &Effect{TargetID: "a", Kind: EffectParry}},
		{"迴避顯示在迴避者", combat.Event{Kind: combat.EventDodged, ActorID: "w", TargetID: "a", SkillID: "pounce_bite"}, &Effect{TargetID: "a", Kind: EffectDodge}},
		{"破綻沒有效果", combat.Event{Kind: combat.EventBroken, ActorID: "w", TargetID: "a"}, nil},
		{"倒地沒有效果", combat.Event{Kind: combat.EventDefeated, ActorID: "a"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lines := New(c, content.StyleMixed, "players", testActors()).Narrate([]combat.Event{tt.event})
			if len(lines) != 1 {
				t.Fatalf("行數 = %d", len(lines))
			}
			if !reflect.DeepEqual(lines[0].Effect, tt.want) {
				t.Errorf("效果 = %+v，預期 %+v", lines[0].Effect, tt.want)
			}
		})
	}
}

// 狀態傷害與回復道具不需要文字，直接檢查事件對應。
func TestEffectOfStatusAndItem(t *testing.T) {
	tests := []struct {
		name  string
		event combat.Event
		want  *Effect
	}{
		{"狀態傷害顯示在受害者", combat.Event{Kind: combat.EventStatusDamage, ActorID: "a", TargetID: "w", Damage: 7}, &Effect{TargetID: "a", Kind: EffectDamage, Amount: 7}},
		{"回復", combat.Event{Kind: combat.EventItemUsed, ActorID: "a", TargetID: "b", Healed: 50}, &Effect{TargetID: "b", Kind: EffectHeal, Amount: 50}},
		{"沒有回復量", combat.Event{Kind: combat.EventItemUsed, ActorID: "a", TargetID: "b"}, nil},
		{"零傷害", combat.Event{Kind: combat.EventHit, ActorID: "a", TargetID: "w"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := effect(tt.event); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("效果 = %+v，預期 %+v", got, tt.want)
			}
		})
	}
}
