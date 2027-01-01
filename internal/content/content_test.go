package content

import (
	"fmt"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

const (
	testSkills = `- id: bite
  name: 撲咬
  attack_type: pierce
  windup: 5
  hits: 1
  hit_interval: 1
  multiplier: 1.0
  sp_cost: 0
  recovery: 4
  cooldown: 0
  interruptible: true
  parryable: true
  blockable: true
  target: single
  motion: 張口咬下
`
	testItems = `- id: fang
  name: 狼牙
  description: 測試用
  kind: material
- id: tonic
  name: 藥水
  description: 測試用
  kind: consumable
  consumable: {effect: heal, ratio: 0.5, windup: 5, recovery: 3, cooldown: 80}
- id: blade
  name: 短刃
  description: 測試用
  kind: equipment
  equipment: {slot: main_hand, weapon: fang_blade, durability: 100, attack: 10, defense: 0, strength: 0, agility: 0}
`
	testWeapons = `- id: fang_blade
  name: 牙刃
  description: 測試用
  starter_equipment: [blade]
  skills: [bite]
  unlock_at: [0]
  basic_attack: {attack_type: slash, windup: 4, recovery: 3, multiplier: 1.0, interruptible: true, motion: 揮刃橫斬}
  defense_chance: {parry: 0.35, dodge: 0.25, block: 0}
`
	testRules = `- id: combat
  sp_regen_idle: 8
  sp_regen_busy: 3
  break_duration: 30
  revive_hp_ratio: 0.3
  ai_stale_ticks: 100
  parry_threat: 50
  reconnect_ticks: 600
  rest_min_ticks: 10
  advance_stages: 10
  advance_min_hp_ratio: 0.35
  stage_time_limit: 9000
  retreat_coin_ratio: 0.5
  switch: {damage_multiplier: 1.5, sp_restore: 20}
  dodge: {windup: 1, window: 6, recovery: 4, sp_cost: 15}
  parry: {windup: 1, window: 4, recovery: 6, sp_cost: 8}
  block: {windup: 1, recovery: 3, damage_multiplier: 0.3, sp_drain: 6, sp_per_hit: 10, break_recovery: 20}
  auto: {sp_reserve: 15, agility_chance: 0.005, reaction_cap: 0.75, defend_parry_bonus: 0.15, defend_dodge_bonus: 0.15, defend_block_bonus: 0.2, defender_target_chance: 0.8, potion_hp_ratio: 0.35}
  damage: {critical_chance: 0.1, critical_multiplier: 1.5, weakness_multiplier: 1.25, variance_min: 0.95, variance_max: 1.05}
  attributes: {agility_baseline: 10, speed_per_agility: 0.005, speed_cap: 0.3, critical_per_agility: 0.003, critical_cap: 0.3, strength_baseline: 4, break_per_strength: 0.5, break_cap: 20}
  party_scaling: {hp_per_member: 0.5, haste_per_member: 0.1, full_party: 3}
  tower: {stages_per_layer: 1, boss_every: 1, stats_per_stage: 0, reward_per_stage: 0, layers: [{multiplier: 1, monsters: [{monsters: [wolf]}], bosses: [{monsters: [wolf]}]}]}
- id: character
  base: {hp: 100, sp: 50, strength: 5, agility: 6}
  skill_slots: 4
  starter_items: [{item: tonic, quantity: 2}]
  per_level: {hp: 10, sp: 1, attribute_points: 3}
  level: {max: 20, exp_base: 60, exp_step: 40}
`
	testMonster = `- id: wolf
  name: 灰狼
  stats:
    hp: 120
    attack: 14
    defense: 0
  weaknesses: [slash]
  moves:
    - skill: bite
      weight: 2
      telegraph: 灰狼壓低身體
  rewards:
    exp: 5
    coins: 3
  drops:
    - item: fang
      chance: 0.5
`
)

const testBrief = `- id: brief
  name: 簡潔
  templates:
    hit: ["{actor} {damage}"]
`

// testMixed 產生齊全的混合風格。
func testMixed() string {
	s := "- id: mixed\n  name: 混合\n  templates:\n"
	for _, key := range TemplateKeys {
		s += fmt.Sprintf("    %s: [\"%s 一\", \"%s 二\", \"%s 三\"]\n", key, key, key, key)
	}
	return s
}

func testFS(overrides map[string]string) fstest.MapFS {
	files := map[string]string{
		"skills/basic.yaml":    testSkills,
		"items/material.yaml":  testItems,
		"monsters/wolf.yaml":   testMonster,
		"weapons/basic.yaml":   testWeapons,
		"rules/combat.yaml":    testRules,
		"narration/mixed.yaml": testMixed(),
		"narration/brief.yaml": testBrief,
	}
	for name, data := range overrides {
		files[name] = data
	}
	fsys := fstest.MapFS{}
	for name, data := range files {
		fsys[name] = &fstest.MapFile{Data: []byte(data)}
	}
	return fsys
}

func TestLoad(t *testing.T) {
	c, err := Load(testFS(nil))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := &Content{
		Recipes: map[string]Recipe{},
		Events:  map[string]StageEvent{},
		Skills: map[string]Skill{"bite": {
			ID: "bite", Name: "撲咬", AttackType: Pierce, Windup: 5, Hits: 1, HitInterval: 1,
			Multiplier: 1, Recovery: 4, Interruptible: true,
			Parryable: true, Blockable: true, Target: Single, Motion: "張口咬下",
		}},
		Weapons: map[string]Weapon{"fang_blade": {ID: "fang_blade", Name: "牙刃", Description: "測試用", SkillIDs: []string{"bite"}, UnlockAt: []int{0},
			BasicAttack:      BasicAttack{AttackType: Slash, Windup: 4, Recovery: 3, Multiplier: 1, Interruptible: true, Motion: "揮刃橫斬"},
			DefenseChance:    DefenseChance{Parry: 0.35, Dodge: 0.25},
			StarterEquipment: []string{"blade"},
		}},
		Rules: CombatRules{
			ReviveRatio: 0.3,
			Damage:      DamageRules{CriticalChance: 0.1, CriticalMultiplier: 1.5, WeaknessMultiplier: 1.25, VarianceMin: 0.95, VarianceMax: 1.05},
			Attributes: AttributeRules{
				AgilityBaseline: 10, SpeedPerAgility: 0.005, SpeedCap: 0.3, CriticalPerAgility: 0.003, CriticalCap: 0.3,
				StrengthBaseline: 4, BreakPerStrength: 0.5, BreakCap: 20,
			},
			Tower: Tower{StagesPerLayer: 1, BossEvery: 1, Layers: []Layer{
				{Multiplier: 1, StatMultiplier: 1, Monsters: [][]string{{"wolf"}}, Bosses: [][]string{{"wolf"}}},
			}},
			PartyScaling: PartyScaling{HPPerMember: 0.5, HastePerMember: 0.1, FullParty: 3},
			SPRegenIdle:  8, SPRegenBusy: 3, BreakDuration: 30, AIStaleTicks: 100, ParryThreat: 50, ReconnectTicks: 600, RestMinTicks: 10, AdvanceStages: 10, AdvanceMinHP: 0.35, StageTimeLimit: 9000, RetreatCoinRatio: 0.5,
			Switch: SwitchRules{DamageMultiplier: 1.5, SPRestore: 20},
			Dodge:  Reaction{Windup: 1, Window: 6, Recovery: 4, SPCost: 15},
			Parry:  Reaction{Windup: 1, Window: 4, Recovery: 6, SPCost: 8},
			Block:  Block{Windup: 1, Recovery: 3, DamageMultiplier: 0.3, SPDrain: 6, SPPerHit: 10, BreakRecovery: 20},
			Auto: AutoRules{
				SPReserve: 15, AgilityChance: 0.005, ReactionCap: 0.75,
				DefendParryBonus: 0.15, DefendDodgeBonus: 0.15, DefendBlockBonus: 0.2, DefenderTargetChance: 0.8,
				PotionHPRatio: 0.35,
			},
		},
		Character: CharacterRules{
			Base:         BaseStats{HP: 100, SP: 50, Strength: 5, Agility: 6},
			StarterItems: []ItemStack{{ItemID: "tonic", Quantity: 2}},
			PerLevel:     LevelGain{HP: 10, SP: 1, AttributePoints: 3},
			Level:        LevelCurve{Max: 20, ExpBase: 60, ExpStep: 40},
			SkillSlots:   4,
			Forging:      ForgingRules{Naming: defaultNaming},
		},
		Items: map[string]Item{
			"fang": {ID: "fang", Name: "狼牙", Description: "測試用", Kind: KindMaterial, Rarity: RarityCommon},
			"tonic": {ID: "tonic", Name: "藥水", Description: "測試用", Kind: KindConsumable, Rarity: RarityCommon,
				Consumable: &Consumable{Effect: EffectHeal, Ratio: 0.5, Windup: 5, Recovery: 3, Cooldown: 80}},
			"blade": {ID: "blade", Name: "短刃", Description: "測試用", Kind: KindEquipment, Rarity: RarityCommon,
				Equipment: &Equipment{Slot: SlotMainHand, WeaponID: "fang_blade", Attack: 10, Durability: 100}},
		},
		Monsters: map[string]Monster{"wolf": {
			ID:         "wolf",
			Name:       "灰狼",
			Stats:      Stats{HP: 120, Attack: 14, Defense: 0},
			Weaknesses: []AttackType{Slash},
			Moves:      []Move{{SkillID: "bite", Weight: 2, Telegraph: "灰狼壓低身體"}},
			Drops:      []Drop{{ItemID: "fang", Chance: 0.5}},
			Rewards:    Rewards{Exp: 5, Coins: 3},
		}},
	}
	// 戰報模板另外在 TestTemplate 驗證。
	want.Styles = c.Styles
	if !reflect.DeepEqual(c, want) {
		t.Errorf("Load =\n%+v\nwant\n%+v", c, want)
	}
}

func TestLoadNewMonsterFile(t *testing.T) {
	second := strings.Replace(testMonster, "id: wolf", "id: alpha_wolf", 1)
	c, err := Load(testFS(map[string]string{"monsters/forest/alpha.yml": second}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Monsters) != 2 {
		t.Errorf("怪物數 = %d，want 2", len(c.Monsters))
	}
}

func TestLoadEmptyListsAndHiddenFiles(t *testing.T) {
	m := strings.Replace(testMonster, "weaknesses: [slash]", "weaknesses: []", 1)
	m = m[:strings.Index(m, "  drops:")] + "  drops: []\n"
	_, err := Load(testFS(map[string]string{"monsters/wolf.yaml": m, "monsters/.gitkeep": "", ".DS_Store": ""}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
}

func TestLoadErrors(t *testing.T) {
	const monsterFile = "monsters/wolf.yaml"
	replace := func(old, new string) map[string]string {
		if !strings.Contains(testMonster, old) {
			t.Fatalf("測試資料沒有 %q", old)
		}
		return map[string]string{monsterFile: strings.Replace(testMonster, old, new, 1)}
	}

	patch := func(file, data string) func(string, string) map[string]string {
		return func(old, new string) map[string]string {
			if !strings.Contains(data, old) {
				t.Fatalf("測試資料沒有 %q", old)
			}
			return map[string]string{file: strings.Replace(data, old, new, 1)}
		}
	}
	skill := patch("skills/basic.yaml", testSkills)
	mixed := patch("narration/mixed.yaml", testMixed())
	brief := patch("narration/brief.yaml", testBrief)
	weapon := patch("weapons/basic.yaml", testWeapons)
	rules := patch("rules/combat.yaml", testRules)

	tests := []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"招式缺時間", skill("  windup: 5\n", ""), []string{"[0].windup: 缺少必填欄位"}},
		{"缺動作描述", skill("  motion: 張口咬下\n", ""), []string{"[0].motion: 缺少必填欄位"}},
		{"缺獎勵", replace("  rewards:\n    exp: 5\n    coins: 3\n", ""), []string{"[0].rewards: 缺少必填欄位"}},
		{"晶幣為負", replace("coins: 3", "coins: -1"), []string{"[0].rewards.coins"}},
		{"起身比例為零", rules("revive_hp_ratio: 0.3", "revive_hp_ratio: 0"), []string{"[0].revive_hp_ratio"}},
		{"混合缺句子", mixed("    hit: [\"hit 一\", \"hit 二\", \"hit 三\"]\n", ""), []string{"[0].templates.hit: 缺少必填欄位"}},
		{"混合句型不足", mixed(", \"hit 三\"", ""), []string{"[0].templates.hit: 至少需要 3 種句型"}},
		{"句型重複", mixed("hit 三", "hit 二"), []string{"[0].templates.hit[2]: 重複的句型"}},
		{"未知代換欄位", brief("{damage}", "{dmg}"), []string{"[0].templates.hit[0]: 未知的代換欄位 {dmg}"}},
		{"未知模板鍵", brief("    hit:", "    hurt:"), []string{"[0].templates.hurt: 未知的欄位"}},
		{"簡潔句型為空", brief("[\"{actor} {damage}\"]", "[]"), []string{"[0].templates.hit: 至少需要 1 種句型"}},
		{"缺簡潔風格", brief("id: brief", "id: other"), []string{`narration: 缺少 ID 為 "brief" 的戰報風格`}},
		{"前搖為零", skill("windup: 5", "windup: 0"), []string{"[0].windup: 必須是不小於 1 的整數"}},
		{"段數為零", skill("hits: 1", "hits: 0"), []string{"[0].hits"}},
		{"間隔為零", skill("hit_interval: 1", "hit_interval: 0"), []string{"[0].hit_interval"}},
		{"倍率為零", skill("multiplier: 1.0", "multiplier: 0"), []string{"[0].multiplier: 必須是大於 0 的數字"}},
		{"倍率無限大", skill("multiplier: 1.0", "multiplier: .inf"), []string{"[0].multiplier"}},
		{"SP 為負", skill("sp_cost: 0", "sp_cost: -1"), []string{"[0].sp_cost"}},
		{"硬直為負", skill("recovery: 4", "recovery: -1"), []string{"[0].recovery"}},
		{"冷卻為負", skill("cooldown: 0", "cooldown: -1"), []string{"[0].cooldown"}},
		{"打斷非布林", skill("interruptible: true", "interruptible: 1"), []string{"[0].interruptible: 必須是 true 或 false"}},
		{"武器招式不存在", weapon("[bite]", "[claw]"), []string{`weapons/basic.yaml:5: [0].skills[0]: 找不到招式 "claw"`}},
		{"武器招式重複", weapon("[bite]", "[bite, bite]"), []string{`[0].skills[1]: 重複的招式 "bite"`}},
		{"武器沒有招式", weapon("[bite]", "[]"), []string{"[0].skills: 至少需要一個招式"}},
		{"武器缺定位說明", weapon("  description: 測試用\n", ""), []string{"[0].description: 缺少必填欄位"}},
		{"缺普通攻擊", weapon("  basic_attack: {attack_type: slash, windup: 4, recovery: 3, multiplier: 1.0, interruptible: true, motion: 揮刃橫斬}\n", ""), []string{"[0].basic_attack: 缺少必填欄位"}},
		{"普通攻擊前搖為零", weapon("windup: 4", "windup: 0"), []string{"[0].basic_attack.windup"}},
		{"缺防禦機率", weapon("  defense_chance: {parry: 0.35, dodge: 0.25, block: 0}\n", ""), []string{"[0].defense_chance: 缺少必填欄位"}},
		{"防禦機率超過一", weapon("parry: 0.35", "parry: 1.1"), []string{"[0].defense_chance.parry: 必須是 0 到 1 的數字"}},
		{"防禦機率為負", weapon("block: 0", "block: -0.1"), []string{"[0].defense_chance.block"}},
		{"缺自動戰鬥數值", rules("  auto: {", "  automatic: {"), []string{"[0].auto: 缺少必填欄位"}},
		{"保留 SP 為負", rules("sp_reserve: 15", "sp_reserve: -1"), []string{"[0].auto.sp_reserve"}},
		{"行動中回復不較慢", rules("sp_regen_busy: 3", "sp_regen_busy: 8"), []string{"[0].sp_regen_busy: 必須小於 sp_regen_idle"}},
		{"缺傷害數值", rules("  damage: {", "  hurt: {"), []string{"[0].damage: 缺少必填欄位"}},
		{"暴擊倍率小於一", rules("critical_multiplier: 1.5", "critical_multiplier: 0.5"), []string{"[0].damage.critical_multiplier: 必須至少為 1"}},
		{"弱點倍率小於一", rules("weakness_multiplier: 1.25", "weakness_multiplier: 0.5"), []string{"[0].damage.weakness_multiplier: 必須至少為 1"}},
		{"浮動上下限顛倒", rules("variance_min: 0.95", "variance_min: 1.2"), []string{"[0].damage.variance_min: 不可大於 variance_max"}},
		{"缺屬性效果", rules("  attributes: {", "  stats: {"), []string{"[0].attributes: 缺少必填欄位"}},
		{"縮短上限為一", rules("speed_cap: 0.3", "speed_cap: 1"), []string{"[0].attributes.speed_cap: 必須小於 1"}},
		{"破綻加成為負", rules("break_per_strength: 0.5", "break_per_strength: -1"), []string{"[0].attributes.break_per_strength"}},
		{"塔的怪物不存在", rules("monsters: [{monsters: [wolf]}]", "monsters: [{monsters: [bear]}]"), []string{`[0].tower.layers[0].monsters[0].monsters[0]: 找不到怪物 "bear"`}},
		{"一關沒有怪物", rules("bosses: [{monsters: [wolf]}]", "bosses: [{monsters: []}]"), []string{"[0].tower.layers[0].bosses[0].monsters: 至少需要一隻怪物"}},
		{"沒有 BOSS 輪替表", rules("bosses: [{monsters: [wolf]}]", "bosses: []"), []string{"[0].tower.layers[0].bosses: 至少需要一組敵人"}},
		{"關數不是 BOSS 間隔的倍數", rules("boss_every: 1", "boss_every: 2"), []string{"[0].tower.stages_per_layer: 必須是 boss_every（2）的倍數"}},
		{"BOSS 間隔為零", rules("boss_every: 1", "boss_every: 0"), []string{"[0].tower.boss_every"}},
		{"層的倍率為零", rules("multiplier: 1, monsters", "multiplier: 0, monsters"), []string{"[0].tower.layers[0].multiplier"}},
		{"缺切換數值", rules("  switch: {", "  swap: {"), []string{"[0].switch: 缺少必填欄位"}},
		{"切換倍率小於一", rules("damage_multiplier: 1.5, sp_restore", "damage_multiplier: 0.5, sp_restore"), []string{"[0].switch.damage_multiplier: 必須至少為 1"}},
		{"切換回復為負", rules("sp_restore: 20", "sp_restore: -1"), []string{"[0].switch.sp_restore"}},
		{"重連時限為零", rules("reconnect_ticks: 600", "reconnect_ticks: 0"), []string{"[0].reconnect_ticks"}},
		{"缺人數縮放", rules("  party_scaling: {", "  scaling: {"), []string{"[0].party_scaling: 缺少必填欄位"}},
		{"縮放為負", rules("hp_per_member: 0.5", "hp_per_member: -1"), []string{"[0].party_scaling.hp_per_member"}},
		{"縮短過多", rules("haste_per_member: 0.1", "haste_per_member: 0.2"), []string{"[0].party_scaling.haste_per_member: 必須小於 0.2"}},
		{"單人倍率消失人數過少", rules("full_party: 3", "full_party: 1"), []string{"[0].party_scaling.full_party"}},
		{"層的怪物倍率為零", rules("layers: [{multiplier: 1,", "layers: [{multiplier: 1, stat_multiplier: 0,"), []string{"layers[0].stat_multiplier"}},
		{"缺角色數值", rules("- id: character", "- id: other"), []string{`rules: 缺少 ID 為 "character"`}},
		{"角色 HP 為零", rules("hp: 100", "hp: 0"), []string{"[1].base.hp"}},
		{"升級經驗為零", rules("exp_base: 60", "exp_base: 0"), []string{"[1].level.exp_base"}},
		{"缺解鎖門檻", weapon("  unlock_at: [0]\n", ""), []string{"[0].unlock_at: 缺少必填欄位"}},
		{"解鎖門檻數量不符", weapon("unlock_at: [0]", "unlock_at: [0, 5]"), []string{"[0].unlock_at: 數量必須與 skills 相同"}},
		{"第一招需解鎖", weapon("unlock_at: [0]", "unlock_at: [3]"), []string{"[0].unlock_at[0]: 第一招必須是 0"}},
		{"招架窗口不較窄", rules("window: 4", "window: 6"), []string{"[0].parry: window 必須小於 dodge 的 window"}},
		{"迴避窗口為零", rules("window: 6", "window: 0"), []string{"[0].dodge.window"}},
		{"缺招架", rules("  parry: {windup: 1, window: 4, recovery: 6, sp_cost: 8}\n", ""), []string{"[0].parry: 缺少必填欄位"}},
		{"格擋沒有減傷", rules("damage_multiplier: 0.3", "damage_multiplier: 1"), []string{"[0].block.damage_multiplier: 必須小於 1"}},
		{"格擋不耗 SP", rules("sp_drain: 6", "sp_drain: 0"), []string{"[0].block.sp_drain"}},
		{"防禦欄位打錯", rules("sp_cost: 15", "sp_cost: 15, sp: 1"), []string{"[0].dodge.sp: 未知的欄位"}},
		{"未知規則", rules("id: combat", "id: other"), []string{`[0].id: 未知的規則 "other"`, `rules: 缺少 ID 為 "combat"`}},
		{"缺名稱", replace("  name: 灰狼\n", ""), []string{"monsters/wolf.yaml:1: [0].name: 缺少必填欄位"}},
		{"缺數值", replace("    defense: 0\n", ""), []string{"monsters/wolf.yaml:4: [0].stats.defense: 缺少必填欄位"}},
		{"缺弱點", replace("  weaknesses: [slash]\n", ""), []string{"[0].weaknesses: 缺少必填欄位"}},
		{"缺預兆", replace("      telegraph: 灰狼壓低身體\n", ""), []string{"monsters/wolf.yaml:9: [0].moves[0].telegraph: 缺少必填欄位"}},
		{"缺權重", replace("      weight: 2\n", ""), []string{"monsters/wolf.yaml:9: [0].moves[0].weight: 缺少必填欄位"}},
		{"權重為零", replace("weight: 2", "weight: 0"), []string{"[0].moves[0].weight: 必須是不小於 1 的整數"}},
		{"怪物招式重複", replace("  rewards:", "    - {skill: bite, weight: 1, telegraph: 低吼}\n  rewards:"), []string{`[0].moves[1].skill: 重複的招式 "bite"`}},
		{"缺可否招架", skill("  parryable: true\n", ""), []string{"skills/basic.yaml:1: [0].parryable: 缺少必填欄位"}},
		{"缺可否格擋", skill("  blockable: true\n", ""), []string{"skills/basic.yaml:1: [0].blockable: 缺少必填欄位"}},
		{"缺範圍", skill("  target: single\n", ""), []string{"skills/basic.yaml:1: [0].target: 缺少必填欄位"}},
		{"未知範圍", skill("target: single", "target: all"), []string{`[0].target: 未知的範圍 "all"`}},
		{"仇恨為負", rules("parry_threat: 50", "parry_threat: -1"), []string{"[0].parry_threat"}},
		{"閒置時間為零", rules("ai_stale_ticks: 100", "ai_stale_ticks: 0"), []string{"[0].ai_stale_ticks"}},
		{"缺掉落表", replace("  drops:\n    - item: fang\n      chance: 0.5\n", ""), []string{"[0].drops: 缺少必填欄位"}},
		{"招式不存在", replace("skill: bite", "skill: claw"), []string{`monsters/wolf.yaml:9: [0].moves[0].skill: 找不到招式 "claw"`}},
		{"道具不存在", replace("item: fang", "item: pelt"), []string{`monsters/wolf.yaml:16: [0].drops[0].item: 找不到道具 "pelt"`}},
		{"沒有招式", replace("  moves:\n    - skill: bite\n      weight: 2\n      telegraph: 灰狼壓低身體\n", "  moves: []\n"), []string{"[0].moves: 至少需要一個招式"}},
		{"未知欄位", replace("  name: 灰狼\n", "  name: 灰狼\n  nmae: 灰狼\n"), []string{"monsters/wolf.yaml:3: [0].nmae: 未知的欄位"}},
		{"重複欄位", replace("  name: 灰狼\n", "  name: 灰狼\n  name: 白狼\n"), []string{"monsters/wolf.yaml:3: [0].name: 欄位重複"}},
		{"空字串", replace("name: 灰狼", `name: ""`), []string{"[0].name: 必須是非空字串"}},
		{"空值", replace("name: 灰狼", "name:"), []string{"[0].name: 必須是非空字串"}},
		{"生命為零", replace("hp: 120", "hp: 0"), []string{"[0].stats.hp: 必須是不小於 1 的整數"}},
		{"數值為負", replace("attack: 14", "attack: -1"), []string{"[0].stats.attack: 必須是不小於 0 的整數"}},
		{"數值非整數", replace("hp: 120", "hp: 1.5"), []string{"[0].stats.hp: 必須是不小於 1 的整數"}},
		{"機率為零", replace("chance: 0.5", "chance: 0"), []string{"[0].drops[0].chance: 必須是大於 0、不超過 1 的數字"}},
		{"機率超過一", replace("chance: 0.5", "chance: 1.01"), []string{"[0].drops[0].chance"}},
		{"機率非數字", replace("chance: 0.5", "chance: .nan"), []string{"[0].drops[0].chance"}},
		{"未知屬性", replace("[slash]", "[fire]"), []string{`[0].weaknesses[0]: 未知的攻擊屬性 "fire"`}},
		{"重複屬性", replace("[slash]", "[slash, slash]"), []string{`[0].weaknesses[1]: 重複的屬性 "slash"`}},
		{"清單型別錯誤", replace("weaknesses: [slash]", "weaknesses: slash"), []string{"[0].weaknesses: 必須是清單"}},
		{"ID 格式", replace("id: wolf", "id: Wolf-1"), []string{"[0].id: ID"}},
		{
			"跨檔重複 ID",
			map[string]string{"monsters/z.yaml": testMonster},
			[]string{`monsters/z.yaml:1: [0].id: ID "wolf" 重複，已定義於 monsters/wolf.yaml:1`},
		},
		{
			"招式缺屬性",
			map[string]string{"skills/basic.yaml": "- id: bite\n  name: 撲咬\n"},
			[]string{"skills/basic.yaml:1: [0].attack_type: 缺少必填欄位"},
		},
		{
			"道具缺名稱",
			map[string]string{"items/material.yaml": "- id: fang\n"},
			[]string{"items/material.yaml:1: [0].name: 缺少必填欄位"},
		},
		{
			"一次回報所有錯誤",
			replace("  name: 灰狼\n", "  extra: 1\n"),
			[]string{"[0].name: 缺少必填欄位", "[0].extra: 未知的欄位"},
		},
		{
			"道具缺少說明",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, kind: material}\n"},
			[]string{"[0].description: 缺少必填欄位"},
		},
		{
			"未知道具分類",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: junk}\n"},
			[]string{`[0].kind: 未知的分類 "junk"`},
		},
		{
			"未知的稀有度",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: material, rarity: mythic}\n"},
			[]string{`[0].rarity: 未知的稀有度 "mythic"`},
		},
		{
			"非飾品設定特效",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: equipment, equipment: {slot: body, effects: {sp_regen: 2}}}\n"},
			[]string{"[0].equipment.effects: 只有飾品可以設定特效"},
		},
		{
			"特效不可為空",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: equipment, equipment: {slot: accessory, effects: {}}}\n"},
			[]string{"至少要設定一種特效"},
		},
		{
			"迴避率超過 1",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: equipment, equipment: {slot: accessory, effects: {dodge_chance: 1.5}}}\n"},
			[]string{"[0].equipment.effects.dodge_chance"},
		},
		{
			"招架提升缺持續時間",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: equipment, equipment: {slot: accessory, effects: {parry_attack: {ratio: 0.2}}}}\n"},
			[]string{"duration: 缺少必填欄位"},
		},
		{
			"未知的特效",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: equipment, equipment: {slot: accessory, effects: {luck: 3}}}\n"},
			[]string{"luck: 未知的欄位"},
		},
		{
			"收購價高於販售價",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: material, price: 5, sell_price: 6}\n"},
			[]string{"[0].sell_price: 收購價 6 不可高於販售價 5"},
		},
		{
			"價格為負數",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: material, price: -1}\n"},
			[]string{"[0].price:"},
		},
		{
			"消耗品缺效果數值",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: consumable, consumable: {effect: heal, windup: 1, recovery: 0, cooldown: 0}}\n"},
			[]string{"[0].consumable.ratio: 缺少必填欄位"},
		},
		{
			"裝備武器不存在",
			map[string]string{"items/extra.yaml": "- {id: x, name: 甲, description: 測試用, kind: equipment, equipment: {slot: main_hand, weapon: none, durability: 5, attack: 1, defense: 0, strength: 0, agility: 0}}\n"},
			[]string{`找不到武器 "none"`},
		},
		{
			"起始裝備不是裝備",
			map[string]string{"weapons/basic.yaml": strings.Replace(testWeapons, "[blade]", "[fang]", 1)},
			[]string{`starter_equipment[0]: 找不到裝備 "fang"`, "缺少主手裝備"},
		},
		{"語法錯誤", map[string]string{monsterFile: "- id: [\n"}, []string{"monsters/wolf.yaml: YAML 語法錯誤"}},
		{"空檔案", map[string]string{monsterFile: ""}, []string{"monsters/wolf.yaml: 檔案沒有內容"}},
		{"空清單", map[string]string{monsterFile: "[]\n"}, []string{"清單是空的"}},
		{"最外層非清單", map[string]string{monsterFile: "id: wolf\n"}, []string{"monsters/wolf.yaml:1: 必須是清單"}},
		{"元素非物件", map[string]string{monsterFile: "- wolf\n"}, []string{"[0]: 必須是欄位對應"}},
		{"多份文件", map[string]string{monsterFile: testMonster + "---\n[]\n"}, []string{"只能有一份 YAML 文件"}},
		{"副檔名錯誤", map[string]string{"monsters/wolf.txt": "x"}, []string{"monsters/wolf.txt: 副檔名"}},
		{"未知目錄", map[string]string{"monster/wolf.yaml": testMonster}, []string{"monster: 未知的項目"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, err := Load(testFS(tt.files))
			if err == nil {
				t.Fatal("Load 應回傳錯誤")
			}
			if c != nil {
				t.Error("失敗時 Content 應為 nil")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("錯誤 =\n%v\n應包含 %q", err, want)
				}
			}
		})
	}
}

func TestTemplate(t *testing.T) {
	c, err := Load(testFS(nil))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		style, key string
		n          int
		want       string
	}{
		{StyleMixed, "hit", 0, "hit 一"},
		{StyleMixed, "hit", 4, "hit 二"},
		{StyleBrief, "hit", 3, "{actor} {damage}"},
		{StyleBrief, "dodged", 2, "dodged 三"},
		{"unknown", "dodged", 0, "dodged 一"},
		{StyleMixed, "unknown", 0, ""},
	}
	for _, tt := range tests {
		if got := c.Template(tt.style, tt.key, tt.n); got != tt.want {
			t.Errorf("Template(%s, %s, %d) = %q，want %q", tt.style, tt.key, tt.n, got, tt.want)
		}
	}
	if got := c.StyleIDs(); !reflect.DeepEqual(got, []string{StyleBrief, StyleMixed}) {
		t.Errorf("StyleIDs = %v", got)
	}
}

func TestLoadMissingDirectory(t *testing.T) {
	fsys := testFS(nil)
	delete(fsys, "items/material.yaml")
	_, err := Load(fsys)
	if err == nil || !strings.Contains(err.Error(), "讀取目錄 items") {
		t.Errorf("err = %v，應指出缺少 items 目錄", err)
	}
}

// 專案附帶的內容必須能通過驗證。
func TestLoadProjectContent(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Monsters) == 0 {
		t.Error("content/ 沒有任何怪物")
	}
	if len(c.Weapons) != 5 {
		t.Errorf("武器數 = %d，want 5", len(c.Weapons))
	}
	for id, w := range c.Weapons {
		if len(w.SkillIDs) != 6 {
			t.Errorf("%s 的劍技數 = %d，want 6", id, len(w.SkillIDs))
		} else {
			// 追加劍技（CBT-24）：熟練度 250 的範圍劍技與 400 的高階單體劍技。
			if !slices.Equal(w.UnlockAt, []int{0, 20, 60, 140, 250, 400}) {
				t.Errorf("%s 的解鎖熟練度 = %v", id, w.UnlockAt)
			}
			if a, h := c.Skills[w.SkillIDs[4]], c.Skills[w.SkillIDs[5]]; a.Target != Area || h.Target != Single || len(h.ComboFrom) != 1 {
				t.Errorf("%s 的追加劍技 = %s（%s）、%s（%s）", id, a.ID, a.Target, h.ID, h.Target)
			}
		}
	}
}

func TestProjectItemPrices(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	// 起始裝備與起始消耗品商店都買得到，賣價不高於買價（Load 已驗證）。
	for _, id := range []string{"healing_potion", "revive_crystal", "iron_sword", "iron_rapier", "iron_great_axe", "iron_dagger", "iron_spear", "leather_armor"} {
		if it := c.Items[id]; it.Price <= 0 || it.SellPrice <= 0 {
			t.Errorf("%s 買價 %d 賣價 %d", id, it.Price, it.SellPrice)
		}
	}
	if it := c.Items["wolf_pelt"]; it.Price != 0 || it.SellPrice <= 0 {
		t.Errorf("素材只收購不販售：%+v", it)
	}
}

const (
	bossSkills = testSkills + `- id: roar
  name: 震地咆哮
  attack_type: blunt
  windup: 30
  hits: 1
  hit_interval: 1
  multiplier: 2.0
  sp_cost: 0
  recovery: 10
  cooldown: 100
  interruptible: true
  parryable: false
  blockable: false
  target: area
  motion: 仰頭怒吼
`
	bossMonster = `- id: king
  name: 獸王
  stats: {hp: 500, attack: 20, defense: 3}
  weaknesses: []
  moves:
    - {skill: bite, weight: 2, telegraph: 後腿蓄力}
  phases:
    - hp_below: 0.6
      line: 獸王仰天長嚎
      moves:
        - {skill: roar, weight: 1, telegraph: 深吸一口氣, heavy: true}
        - {skill: bite, weight: 2, telegraph: 後腿蓄力}
    - hp_below: 0.25
      line: 雙眼轉為血紅
      moves:
        - {skill: roar, weight: 3, telegraph: 深吸一口氣, heavy: true}
  enrage:
    after: 6000
    attack_multiplier: 1.8
    line: 獸王徹底發狂
  rewards: {exp: 100, coins: 80}
  drops: []
`
)

func bossFS(monster string) fstest.MapFS {
	return testFS(map[string]string{"skills/basic.yaml": bossSkills, "monsters/king.yaml": monster})
}

func TestLoadBoss(t *testing.T) {
	c, err := Load(bossFS(bossMonster))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	king := c.Monsters["king"]
	if len(king.Phases) != 2 || king.Phases[0].HPBelow != 0.6 || king.Phases[1].HPBelow != 0.25 || king.Phases[1].Line != "雙眼轉為血紅" {
		t.Errorf("階段 = %+v", king.Phases)
	}
	if m := king.Phases[0].Moves[0]; m.SkillID != "roar" || !m.Heavy || m.Telegraph != "深吸一口氣" {
		t.Errorf("階段招式 = %+v", m)
	}
	if king.Moves[0].Heavy {
		t.Error("沒有標記的招式不是大招")
	}
	if e := king.Enrage; e == nil || *e != (Enrage{After: 6000, AttackMultiplier: 1.8, Line: "獸王徹底發狂"}) {
		t.Errorf("狂暴 = %+v", king.Enrage)
	}
	// 沒有階段與狂暴的怪物維持原樣。
	plain, err := Load(testFS(nil))
	if err != nil {
		t.Fatal(err)
	}
	if w := plain.Monsters["wolf"]; len(w.Phases) != 0 || w.Enrage != nil {
		t.Errorf("一般怪物不應有階段或狂暴：%+v", w)
	}
}

func TestLoadBossErrors(t *testing.T) {
	tests := []struct {
		name, old, new, want string
	}{
		{"門檻為 0", "hp_below: 0.6", "hp_below: 0", "phases[0].hp_below: 必須是大於 0、小於 1"},
		{"門檻為 1", "hp_below: 0.6", "hp_below: 1", "phases[0].hp_below: 必須是大於 0、小於 1"},
		{"門檻未遞減", "hp_below: 0.25", "hp_below: 0.6", "phases[1].hp_below: 必須小於前一階段的門檻 0.6"},
		{"階段缺台詞", "      line: 獸王仰天長嚎\n", "", "phases[0].line: 缺少必填欄位"},
		{"階段空招式", "      moves:\n        - {skill: roar, weight: 3, telegraph: 深吸一口氣, heavy: true}\n", "      moves: []\n", "phases[1].moves: 至少需要一個招式"},
		{"階段招式不存在", "skill: roar, weight: 3", "skill: ghost, weight: 3", `phases[1].moves[0].skill: 找不到招式 "ghost"`},
		{"階段招式重複", "- {skill: bite, weight: 2, telegraph: 後腿蓄力}\n    - hp_below", "- {skill: bite, weight: 2, telegraph: 後腿蓄力}\n        - {skill: bite, weight: 1, telegraph: 後腿蓄力}\n    - hp_below", "重複的招式"},
		{"同招式預兆不一致", "weight: 2, telegraph: 後腿蓄力}\n    - hp_below", "weight: 2, telegraph: 另一段文字}\n    - hp_below", `招式 "bite" 在各階段的預兆文字與 heavy 必須相同`},
		{"大招前搖太短", "skill: bite, weight: 2, telegraph: 後腿蓄力}\n  phases", "skill: bite, weight: 2, telegraph: 後腿蓄力, heavy: true}\n  phases", `大招 "bite" 的前搖是 5 tick，必須介於 20 與 40`},
		{"未知的階段欄位", "      line: 獸王仰天長嚎\n", "      line: 獸王仰天長嚎\n      extra: 1\n", "phases[0].extra: 未知的欄位"},
		{"狂暴時限 0", "after: 6000", "after: 0", "enrage.after"},
		{"狂暴倍率 1", "attack_multiplier: 1.8", "attack_multiplier: 1", "enrage.attack_multiplier: 必須是大於 1 的數字"},
		{"狂暴缺台詞", "    line: 獸王徹底發狂\n", "", "enrage.line: 缺少必填欄位"},
		{"未知的狂暴欄位", "    line: 獸王徹底發狂\n", "    line: 獸王徹底發狂\n    extra: 1\n", "enrage.extra: 未知的欄位"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if !strings.Contains(bossMonster, tt.old) {
				t.Fatalf("測試資料沒有 %q", tt.old)
			}
			_, err := Load(bossFS(strings.Replace(bossMonster, tt.old, tt.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("錯誤 =\n%v\n應包含 %q", err, tt.want)
			}
		})
	}
}

// 兩層、每層 20 關、每 10 關一隻 BOSS，第 1 層第 10 關開放第 2 層。
func TestTower(t *testing.T) {
	groups := func(ids ...string) [][]string {
		var out [][]string
		for _, id := range ids {
			out = append(out, []string{id})
		}
		return out
	}
	tower := Tower{StagesPerLayer: 20, BossEvery: 10, StatsPerStage: 0.5, RewardPerStage: 0.25, Layers: []Layer{
		{Multiplier: 1, StatMultiplier: 1, StatsPerStage: 0.5, OpenNextAt: 10, Monsters: groups("a", "b"), Bosses: groups("x", "y")},
		{Multiplier: 3, StatMultiplier: 2, StatsPerStage: 1, Monsters: groups("c"), Bosses: groups("z")},
	}}
	stages := []struct {
		n             int
		monster       string
		boss          bool
		stats, reward float64
		next          int
		unlocks       []int
	}{
		{1, "a", false, 1, 1, 2, nil},
		{2, "b", false, 1.5, 1.25, 3, nil},
		{9, "a", false, 5, 3, 10, nil},
		{10, "x", true, 5.5, 3.25, 11, []int{11, 21}},
		{11, "b", false, 6, 3.5, 12, nil},   // 輪替不計 BOSS 關
		{20, "y", true, 10.5, 5.75, 0, nil}, // 本層最後一關
		{21, "c", false, 2, 3, 22, nil},
		{30, "z", true, 20, 9.75, 31, []int{31}},
		{40, "z", true, 40, 17.25, 0, nil},
	}
	for _, tc := range stages {
		got, ok := tower.Stage(tc.n)
		if !ok || !slices.Equal(got.MonsterIDs, []string{tc.monster}) || got.Boss != tc.boss || got.StatScale != tc.stats || got.RewardScale != tc.reward {
			t.Errorf("Stage(%d) = %+v, %v", tc.n, got, ok)
		}
		if next, ok := tower.Next(tc.n); next != tc.next || ok != (tc.next > 0) {
			t.Errorf("Next(%d) = %d, %v，want %d", tc.n, next, ok, tc.next)
		}
		if got := tower.Unlocks(tc.n); !slices.Equal(got, tc.unlocks) {
			t.Errorf("Unlocks(%d) = %v，want %v", tc.n, got, tc.unlocks)
		}
		layer, stage := tower.Split(tc.n)
		if tower.At(layer, stage) != tc.n || layer != (tc.n-1)/20+1 {
			t.Errorf("Split(%d) = %d, %d", tc.n, layer, stage)
		}
	}
	for _, n := range []int{-1, 0, 41} {
		if _, ok := tower.Stage(n); ok {
			t.Errorf("Stage(%d) 應該沒有內容", n)
		}
		if _, ok := tower.Next(n); ok {
			t.Errorf("Next(%d) 應該沒有下一關", n)
		}
	}
	for _, tc := range []struct {
		unlocked []int
		want     []int
	}{
		{nil, []int{1}},
		{[]int{1}, []int{1}},
		{[]int{11}, []int{1, 11}},
		{[]int{11, 1}, []int{1, 11, 21}},
		{[]int{99, 11, 11}, []int{1, 11, 21, 31}}, // 超出塔的紀錄忽略
		{[]int{0, 0}, []int{1}},
	} {
		if got := tower.StartStages(tc.unlocked); !slices.Equal(got, tc.want) {
			t.Errorf("StartStages(%v) = %v，want %v", tc.unlocked, got, tc.want)
		}
	}
}

// 專案內容是三層百關，擊敗第 1、2 層第 50 關開放下一層。
func TestProjectTower(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	tower := c.Rules.Tower
	if len(tower.Layers) != 3 || tower.StagesPerLayer != 100 || tower.BossEvery != 10 || tower.Layers[0].OpenNextAt != 50 || tower.Layers[1].OpenNextAt != 50 {
		t.Fatalf("塔 = %+v", tower)
	}
	used := map[string]bool{}
	for n := 1; n <= tower.Total(); n++ {
		s, ok := tower.Stage(n)
		if !ok {
			t.Fatalf("第 %d 關沒有內容", n)
		}
		used[strings.Join(s.MonsterIDs, "+")] = true
	}
	if len(used) != 23 {
		t.Errorf("出現的敵人配置 = %d 種，want 15", len(used))
	}
}

func TestProjectAccessoryEffects(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	tests := []struct {
		id     string
		rarity Rarity
		want   Effects
	}{
		{"wind_ring", RarityFine, Effects{DodgeChance: 0.08}},
		{"calm_pendant", RarityRare, Effects{SPRegen: 3}},
		{"riposte_badge", RarityRare, Effects{ParryAttack: 0.25, ParryDuration: 30}},
		{"fang_charm", RarityCommon, Effects{}},
	}
	for _, tt := range tests {
		it := c.Items[tt.id]
		if it.Rarity != tt.rarity || it.Equipment == nil || it.Equipment.Effects != tt.want {
			t.Errorf("%s: rarity %q effects %+v，want %q %+v", tt.id, it.Rarity, it.Equipment, tt.rarity, tt.want)
		}
	}
}

func TestEffectsAddAndDescribe(t *testing.T) {
	a := Effects{DodgeChance: 0.08, SPRegen: 3, ParryAttack: 0.25, ParryDuration: 30}
	b := Effects{DodgeChance: 0.05, ParryAttack: 0.1, ParryDuration: 50}
	got := a.Add(b)
	want := Effects{DodgeChance: 0.13, SPRegen: 3, ParryAttack: 0.35, ParryDuration: 50}
	if math.Abs(got.DodgeChance-want.DodgeChance) > 1e-9 || math.Abs(got.ParryAttack-want.ParryAttack) > 1e-9 ||
		got.SPRegen != want.SPRegen || got.ParryDuration != want.ParryDuration {
		t.Errorf("Add = %+v，want %+v", got, want)
	}
	desc := a.Describe()
	wantDesc := []string{"自動迴避率 +8%", "SP 回復 +3／秒", "招架後 3.0 秒內攻擊 +25%"}
	if !slices.Equal(desc, wantDesc) {
		t.Errorf("Describe = %v，want %v", desc, wantDesc)
	}
	if got := (Effects{}).Describe(); len(got) != 0 {
		t.Errorf("沒有特效時 Describe = %v", got)
	}
}

const vestItem = "- {id: vest, name: 皮衣, description: 測試用, kind: equipment, equipment: {slot: body, attack: 0, defense: 3, strength: 0, agility: 0}}\n"

func TestLoadRecipes(t *testing.T) {
	const recipes = `- id: forge_blade
  item: blade
  coins: 20
  materials: [{item: fang, quantity: 3}]
- id: forge_vest
  item: vest
  coins: 20
  materials: [{item: fang, quantity: 3}]
  quality: {min: 90, max: 110}
- id: brew_tonic
  item: tonic
  quantity: 2
  coins: 5
  materials: [{item: fang, quantity: 1}]
`
	c, err := Load(testFS(map[string]string{"recipes/basic.yaml": recipes, "items/vest.yaml": vestItem}))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := map[string]Recipe{
		"forge_blade": {ID: "forge_blade", ItemID: "blade", Quantity: 1, Coins: 20,
			Materials: []ItemStack{{"fang", 3}}, Named: true},
		"forge_vest": {ID: "forge_vest", ItemID: "vest", Quantity: 1, Coins: 20,
			Materials: []ItemStack{{"fang", 3}}, Quality: &QualityRange{Min: 90, Max: 110}},
		"brew_tonic": {ID: "brew_tonic", ItemID: "tonic", Quantity: 2, Coins: 5, Materials: []ItemStack{{"fang", 1}}},
	}
	if !reflect.DeepEqual(c.Recipes, want) {
		t.Errorf("Recipes = %+v，want %+v", c.Recipes, want)
	}
}

func TestLoadRecipeErrors(t *testing.T) {
	const ok = "  coins: 5\n  materials: [{item: fang, quantity: 1}]\n"
	tests := []struct{ name, recipe, want string }{
		{"找不到產物", "- id: r\n  item: nope\n" + ok, "找不到道具"},
		{"缺素材", "- id: r\n  item: tonic\n  coins: 5\n", "materials: 缺少必填欄位"},
		{"素材清單是空的", "- id: r\n  item: tonic\n  coins: 5\n  materials: []\n", "至少需要一種素材"},
		{"素材不是素材類", "- id: r\n  item: tonic\n  coins: 5\n  materials: [{item: tonic, quantity: 1}]\n", "找不到素材"},
		{"素材重複", "- id: r\n  item: tonic\n  coins: 5\n  materials: [{item: fang, quantity: 1}, {item: fang, quantity: 2}]\n", "重複的素材"},
		{"素材數量為零", "- id: r\n  item: tonic\n  coins: 5\n  materials: [{item: fang, quantity: 0}]\n", "quantity"},
		{"裝備缺品質", "- id: r\n  item: vest\n" + ok, "製作裝備需要設定品質範圍"},
		{"武器設品質", "- id: r\n  item: blade\n" + ok + "  quality: {min: 90, max: 110}\n", "武器由名字決定能力值"},
		{"裝備設數量", "- id: r\n  item: vest\n  quantity: 2\n" + ok + "  quality: {min: 90, max: 110}\n", "裝備一次只製作一件"},
		{"藥水設品質", "- id: r\n  item: tonic\n" + ok + "  quality: {min: 90, max: 110}\n", "只有裝備有品質"},
		{"下限高於上限", "- id: r\n  item: vest\n" + ok + "  quality: {min: 120, max: 110}\n", "不可高於上限"},
		{"品質為零", "- id: r\n  item: vest\n" + ok + "  quality: {min: 0, max: 110}\n", "min"},
		{"晶幣為負", "- id: r\n  item: tonic\n  coins: -1\n  materials: [{item: fang, quantity: 1}]\n", "coins"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(testFS(map[string]string{"recipes/basic.yaml": tt.recipe, "items/vest.yaml": vestItem}))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v，want 含 %q", err, tt.want)
			}
		})
	}
}

func TestForgingFloor(t *testing.T) {
	q := QualityRange{Min: 85, Max: 115}
	r := ForgingRules{Gain: 1, PointsPerStep: 4}
	for _, tt := range []struct{ points, want int }{{0, 85}, {3, 85}, {4, 86}, {40, 95}, {120, 115}, {1000, 115}} {
		if got := r.Floor(q, tt.points); got != tt.want {
			t.Errorf("Floor(%d) = %d，want %d", tt.points, got, tt.want)
		}
	}
	if got := (ForgingRules{}).Floor(q, 500); got != 85 {
		t.Errorf("沒有設定熟練度數值時 Floor = %d，want 85", got)
	}
}

func TestScaleStat(t *testing.T) {
	for _, tt := range []struct{ base, quality, want int }{{8, 100, 8}, {8, 85, 7}, {8, 115, 9}, {0, 120, 0}, {300, 107, 321}, {2, 110, 2}, {2, 125, 3}} {
		if got := ScaleStat(tt.base, tt.quality); got != tt.want {
			t.Errorf("ScaleStat(%d, %d) = %d，want %d", tt.base, tt.quality, got, tt.want)
		}
	}
}

func TestProjectRecipes(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(c.Recipes) == 0 {
		t.Fatal("content/ 沒有任何配方")
	}
	if c.Character.Forging.Gain < 1 || c.Character.Forging.PointsPerStep < 1 {
		t.Errorf("Forging = %+v，應設定鍛造熟練度數值", c.Character.Forging)
	}
	for _, r := range c.Recipes {
		item := c.Items[r.ItemID]
		named := item.Equipment != nil && item.Equipment.Slot == SlotMainHand
		if r.Named != named || (item.Kind == KindEquipment && !named) != (r.Quality != nil) {
			t.Errorf("%s: 品質範圍與產物分類不一致", r.ID)
		}
	}
}

func TestProjectEnhanceRules(t *testing.T) {
	c, err := Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	r := c.Character.Enhance
	if r.MaxLevel() != 10 || len(r.Directions) != 5 || r.Boost.ItemID == "" {
		t.Fatalf("Enhance = %+v，應有 10 級、5 個方向與輔助素材", r)
	}
	for i := 1; i < len(r.Levels); i++ {
		if r.Levels[i].Success > r.Levels[i-1].Success || r.Levels[i].Coins < r.Levels[i-1].Coins {
			t.Errorf("+%d：成功率應隨等級下降、晶幣應隨等級上升", i+1)
		}
	}
	heavy, _ := r.Direction("heavy")
	for _, tt := range []struct {
		name     string
		level    int
		dir      EnhanceDirection
		boosters int
		want     float64
	}{
		{"沉重方向減少成功率", 0, heavy, 0, 0.9},
		{"輔助素材超過上限只算上限", 5, EnhanceDirection{}, 99, 0.8},
		{"不超過 100%", 0, EnhanceDirection{}, 4, 1},
		{"不低於 0", 9, EnhanceDirection{SuccessPenalty: 0.5}, 0, 0},
		{"超過最高等級", 10, EnhanceDirection{}, 0, 0},
	} {
		if got := r.SuccessRate(tt.level, tt.dir, tt.boosters); got < tt.want-1e-9 || got > tt.want+1e-9 {
			t.Errorf("%s: 成功率 %v，want %v", tt.name, got, tt.want)
		}
	}
}
