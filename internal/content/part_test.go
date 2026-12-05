package content

import (
	"strings"
	"testing"
	"testing/fstest"
)

const (
	partsSkills = bossSkills + `- id: call
  name: 召喚衛兵
  attack_type: blunt
  windup: 25
  hits: 1
  hit_interval: 1
  multiplier: 1.0
  sp_cost: 0
  recovery: 10
  cooldown: 100
  interruptible: false
  parryable: false
  blockable: false
  target: area
  motion: 仰天長嚎
  summon: {monster: cub, count: 2, max: 3}
- id: axe_hit
  name: 重斧
  attack_type: blunt
  windup: 8
  hits: 1
  hit_interval: 1
  multiplier: 1.0
  sp_cost: 0
  recovery: 6
  cooldown: 0
  interruptible: true
  parryable: true
  blockable: true
  target: single
  motion: 掄斧
  part_multiplier: 2.0
`
	partsMonsters = `- id: king
  name: 獸王
  stats: {hp: 500, attack: 20, defense: 3}
  weaknesses: []
  moves:
    - {skill: bite, weight: 2, telegraph: 後腿蓄力}
    - {skill: roar, weight: 1, telegraph: 深吸一口氣, heavy: true}
    - {skill: call, weight: 1, telegraph: 仰天長嚎, heavy: true}
  parts:
    - id: claw
      name: 左前爪
      hp: 300
      types: [slash]
      seals: [roar]
      drops:
        - {item: fang, chance: 1}
    - id: tusk
      name: 獠牙
      hp: 400
      types: [pierce, blunt]
      weaken:
        - {skill: bite, multiplier: 0.6}
  last_hit_drop: {item: fang, chance: 0.5}
  rewards: {exp: 100, coins: 80}
  drops: []
- id: cub
  name: 幼獸
  stats: {hp: 50, attack: 8, defense: 1}
  weaknesses: [slash]
  moves:
    - {skill: bite, weight: 1, telegraph: 齜牙}
  rewards: {exp: 0, coins: 0}
  drops: []
`
)

func partsFS(monsters string) fstest.MapFS {
	return testFS(map[string]string{"skills/basic.yaml": partsSkills, "monsters/king.yaml": monsters})
}

func TestLoadPartsSummonAndLastHit(t *testing.T) {
	// 召喚的怪物 cub 排在 king 之後，仍能通過驗證。
	c, err := Load(partsFS(partsMonsters))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	king := c.Monsters["king"]
	if len(king.Parts) != 2 {
		t.Fatalf("部位 = %+v", king.Parts)
	}
	claw := king.Parts[0]
	if claw.ID != "claw" || claw.Name != "左前爪" || claw.HP != 300 || len(claw.Types) != 1 || claw.Types[0] != Slash ||
		len(claw.Seals) != 1 || claw.Seals[0] != "roar" || len(claw.Drops) != 1 || claw.Drops[0].ItemID != "fang" {
		t.Errorf("左前爪 = %+v", claw)
	}
	if w := king.Parts[1].Weaken; len(w) != 1 || w[0] != (Weaken{SkillID: "bite", Multiplier: 0.6}) {
		t.Errorf("獠牙削弱 = %+v", w)
	}
	if d := king.LastHitDrop; d == nil || d.ItemID != "fang" || d.Chance != 0.5 {
		t.Errorf("最後一擊掉落 = %+v", d)
	}
	if s := c.Skills["call"].Summon; s == nil || *s != (Summon{MonsterID: "cub", Count: 2, Max: 3}) {
		t.Errorf("召喚 = %+v", s)
	}
	if got := c.Skills["axe_hit"].PartMultiplier; got != 2 {
		t.Errorf("部位倍率 = %v", got)
	}
	if got := c.Skills["bite"].PartMultiplier; got != 0 || c.Skills["bite"].Summon != nil {
		t.Errorf("一般招式不應有部位倍率或召喚：%+v", c.Skills["bite"])
	}
	if cub := c.Monsters["cub"]; len(cub.Parts) != 0 || cub.LastHitDrop != nil {
		t.Errorf("小怪 = %+v", cub)
	}
}

func TestLoadPartsErrors(t *testing.T) {
	tests := []struct {
		name, old, new, want string
	}{
		{"部位 ID 重複", "id: tusk", "id: claw", `部位 ID "claw" 重複`},
		{"部位缺屬性", "types: [pierce, blunt]", "types: []", "parts[1].types: 至少需要一種屬性"},
		{"屬性重複", "types: [pierce, blunt]", "types: [pierce, pierce]", `重複的屬性 "pierce"`},
		{"耐久 0", "hp: 300", "hp: 0", "parts[0].hp"},
		{"封鎖不存在的招式", "seals: [roar]", "seals: [ghost]", `怪物 "king" 的招式中沒有 "ghost"`},
		{"全部封鎖", "seals: [roar]", "seals: [roar, bite, call]", "全部部位破壞後，有招式組沒有可用的招式"},
		{"削弱不存在的招式", "skill: bite, multiplier: 0.6", "skill: ghost, multiplier: 0.6", `怪物 "king" 的招式中沒有 "ghost"`},
		{"削弱倍率不小於 1", "multiplier: 0.6", "multiplier: 1", "parts[1].weaken[0].multiplier: 必須小於 1"},
		{"未知的部位欄位", "      hp: 300\n", "      hp: 300\n      extra: 1\n", "parts[0].extra: 未知的欄位"},
		{"部位掉落的道具不存在", "item: fang, chance: 1", "item: ghost, chance: 1", `找不到道具 "ghost"`},
		{"部位召喚的怪物不存在", "      seals: [roar]\n", "      seals: [roar]\n      summon: {monster: ghost, count: 1, max: 1}\n", `parts[0].summon.monster: 找不到怪物 "ghost"`},
		{"部位召喚的怪物不可再召喚", "      seals: [roar]\n", "      seals: [roar]\n      summon: {monster: king, count: 1, max: 1}\n", "不可再召喚"},
		{"最後一擊掉落的道具不存在", "last_hit_drop: {item: fang", "last_hit_drop: {item: ghost", `找不到道具 "ghost"`},
		{"最後一擊機率 0", "chance: 0.5}", "chance: 0}", "last_hit_drop.chance"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(partsMonsters, tt.old) {
				t.Fatalf("測試資料沒有 %q", tt.old)
			}
			_, err := Load(partsFS(strings.Replace(partsMonsters, tt.old, tt.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("錯誤 =\n%v\n應包含 %q", err, tt.want)
			}
		})
	}
}

func TestLoadSummonErrors(t *testing.T) {
	tests := []struct {
		name  string
		skill [2]string
		mons  [2]string
		want  string
	}{
		{"召喚的怪物不存在", [2]string{"monster: cub", "monster: ghost"}, [2]string{}, `summon.monster: 找不到怪物 "ghost"`},
		{"上限小於數量", [2]string{"max: 3", "max: 1"}, [2]string{}, "summon.max: 不可小於 count"},
		{"召喚不是範圍招式", [2]string{"target: area\n  motion: 仰天長嚎", "target: single\n  motion: 仰天長嚎"}, [2]string{}, "召喚招式必須是 area"},
		{"小怪不可再召喚", [2]string{}, [2]string{"moves:\n    - {skill: bite, weight: 1, telegraph: 齜牙}", "moves:\n    - {skill: call, weight: 1, telegraph: 長嚎, heavy: true}"}, "不可再召喚"},
		{"部位倍率 0", [2]string{"part_multiplier: 2.0", "part_multiplier: 0"}, [2]string{}, "part_multiplier"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			skills, mons := partsSkills, partsMonsters
			if tt.skill[0] != "" {
				if !strings.Contains(skills, tt.skill[0]) {
					t.Fatalf("測試資料沒有 %q", tt.skill[0])
				}
				skills = strings.Replace(skills, tt.skill[0], tt.skill[1], 1)
			}
			if tt.mons[0] != "" {
				if !strings.Contains(mons, tt.mons[0]) {
					t.Fatalf("測試資料沒有 %q", tt.mons[0])
				}
				mons = strings.Replace(mons, tt.mons[0], tt.mons[1], 1)
			}
			_, err := Load(testFS(map[string]string{"skills/basic.yaml": skills, "monsters/king.yaml": mons}))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("錯誤 =\n%v\n應包含 %q", err, tt.want)
			}
		})
	}
}
