package content

import "slices"

// Tower 是塔的結構（WLD-11）：數層，每層有固定數量的關，每 BossEvery 關是一隻樓層 BOSS。
//
// 「關」以全塔序號表示：第 L 層第 S 關是 (L−1)×StagesPerLayer + S，從 1 起算。
type Tower struct {
	StagesPerLayer int
	BossEvery      int
	// StatsPerStage 與 RewardPerStage 是同一層每往上一關增加的比例：
	// 前者作用在怪物的 HP 與攻擊（各層可覆寫），後者作用在經驗與晶幣。
	StatsPerStage  float64
	RewardPerStage float64
	Layers         []Layer
	// Rare 非 nil 時，非 BOSS 關開戰時有機率額外出現一隻稀有怪（MON-06）。
	Rare *Rare
}

// Rare 是塔的稀有怪設定。
type Rare struct {
	MonsterID string
	Chance    float64 // 0 到 1
}

// Layer 是塔的一層。各關的敵人由輪替表決定：非 BOSS 關依序輪流取 Monsters，
// BOSS 關依序輪流取 Bosses。每一項是一關的敵人 ID，依進場順序。
type Layer struct {
	// Name 與 Description 是出發畫面的層名稱與說明，資料檔可省略。
	Name, Description string
	// Multiplier 是整層的基礎倍率，作用在經驗與晶幣。
	Multiplier float64
	// StatMultiplier 是整層怪物 HP 與攻擊的基礎倍率；StatsPerStage 是本層每往上一關增加的比例。
	// 資料檔省略時分別沿用 Multiplier 與塔的 stats_per_stage。
	StatMultiplier float64
	StatsPerStage  float64
	// OpenNextAt 是擊敗本層哪一關的 BOSS 開放下一層；最高層是 0。
	OpenNextAt int
	Monsters   [][]string
	Bosses     [][]string
}

// Stage 是一關的內容。
type Stage struct {
	MonsterIDs []string
	Boss       bool
	// StatScale 是怪物 HP 與攻擊的倍率，RewardScale 是經驗與晶幣的倍率。
	StatScale   float64
	RewardScale float64
}

// Total 是全塔的關數。
func (t Tower) Total() int { return len(t.Layers) * t.StagesPerLayer }

// Split 回傳第 n 關（全塔序號）所在的層與層內關數，都從 1 起算；n 需至少為 1。
func (t Tower) Split(n int) (layer, stage int) {
	per := max(1, t.StagesPerLayer)
	return (n-1)/per + 1, (n-1)%per + 1
}

// At 回傳第 layer 層第 stage 關的全塔序號。
func (t Tower) At(layer, stage int) int { return (layer-1)*t.StagesPerLayer + stage }

// Stage 回傳第 n 關的內容；超出塔的範圍時 ok 為 false。
func (t Tower) Stage(n int) (s Stage, ok bool) {
	if n < 1 || n > t.Total() {
		return Stage{}, false
	}
	layer, stage := t.Split(n)
	l := t.Layers[layer-1]
	climbed := float64(stage - 1)
	s = Stage{StatScale: l.StatMultiplier * (1 + l.StatsPerStage*climbed), RewardScale: l.Multiplier * (1 + t.RewardPerStage*climbed)}
	bosses := stage / t.BossEvery // 到這一關為止（含）的 BOSS 關數
	if stage%t.BossEvery == 0 {
		s.Boss, s.MonsterIDs = true, l.Bosses[(bosses-1)%len(l.Bosses)]
	} else {
		s.MonsterIDs = l.Monsters[(stage-1-bosses)%len(l.Monsters)]
	}
	return s, true
}

// Next 回傳同一層的下一關；n 已是本層最後一關時 ok 為 false。換層要回城後重新出發。
func (t Tower) Next(n int) (next int, ok bool) {
	if _, stage := t.Split(n); n < 1 || n >= t.Total() || stage >= t.StagesPerLayer {
		return 0, false
	}
	return n + 1, true
}

// Unlocks 回傳首次通過第 n 關可解鎖的起始關（全塔序號）。只有 BOSS 關會解鎖：
// 同一層的下一關，以及在本層的 OpenNextAt 開放下一層的第 1 關。
func (t Tower) Unlocks(n int) []int {
	s, ok := t.Stage(n)
	if !ok || !s.Boss {
		return nil
	}
	var out []int
	layer, stage := t.Split(n)
	if stage < t.StagesPerLayer {
		out = append(out, n+1)
	}
	if layer < len(t.Layers) && stage == t.Layers[layer-1].OpenNextAt {
		out = append(out, t.At(layer+1, 1))
	}
	return out
}

// StartStages 回傳可選的起始關（全塔序號，遞增）。unlocked 的第 i 項是第 i+1 層已解鎖的
// 最高起始關（層內關數），0 代表該層尚未開放；第 1 層第 1 關一定可選。
func (t Tower) StartStages(unlocked []int) []int {
	out := []int{1}
	for i := range t.Layers {
		highest := 0
		if i < len(unlocked) {
			highest = min(unlocked[i], t.StagesPerLayer)
		}
		for stage := 1; t.BossEvery > 0 && stage <= highest; stage += t.BossEvery {
			out = append(out, t.At(i+1, stage))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// OpenLayers 回傳已開放的層數；unlocked 的意義同 StartStages，第 1 層一定開放。
func (t Tower) OpenLayers(unlocked []int) int {
	n := 1
	for i := range min(len(unlocked), len(t.Layers)) {
		if unlocked[i] > 0 {
			n = max(n, i+1)
		}
	}
	return n
}

// has 回報欄位是否出現在資料中。
func (o *object) has(key string) bool {
	_, ok := o.fields[key]
	return ok
}

// parseTower 讀取塔的結構。
func parseTower(parent *object, key string, c *Content) Tower {
	o := parent.object(key)
	if o == nil {
		return Tower{}
	}
	defer o.done()
	t := Tower{
		StagesPerLayer: o.integer("stages_per_layer", 1),
		BossEvery:      o.integer("boss_every", 1),
		StatsPerStage:  o.number("stats_per_stage"),
		RewardPerStage: o.number("reward_per_stage"),
	}
	// 值為 0 表示該欄讀取失敗，已回報過。
	if t.BossEvery > 0 && t.StagesPerLayer%t.BossEvery != 0 {
		o.failField("stages_per_layer", "必須是 boss_every（%d）的倍數，每層最後一關才是樓層 BOSS", t.BossEvery)
	}
	if ro := o.optionalObject("rare"); ro != nil {
		rare := &Rare{MonsterID: ro.str("monster"), Chance: ro.chance("chance")}
		if _, ok := c.Monsters[rare.MonsterID]; rare.MonsterID != "" && !ok {
			ro.failField("monster", "找不到怪物 %q", rare.MonsterID)
		}
		ro.done()
		t.Rare = rare
	}
	list := o.list("layers")
	if list != nil && len(list) == 0 {
		o.failField("layers", "至少需要一層")
	}
	for i, e := range list {
		lo := e.object()
		if lo == nil {
			t.Layers = append(t.Layers, Layer{})
			continue
		}
		l := Layer{Multiplier: lo.positive("multiplier"), Monsters: parseRotation(lo, "monsters", c), Bosses: parseRotation(lo, "bosses", c)}
		if lo.has("name") {
			l.Name = lo.str("name")
		}
		if lo.has("description") {
			l.Description = lo.str("description")
		}
		l.StatMultiplier, l.StatsPerStage = l.Multiplier, t.StatsPerStage
		if lo.has("stat_multiplier") {
			l.StatMultiplier = lo.positive("stat_multiplier")
		}
		if lo.has("stats_per_stage") {
			l.StatsPerStage = lo.number("stats_per_stage")
		}
		if i < len(list)-1 {
			l.OpenNextAt = lo.integer("open_next_at", 1)
			if t.BossEvery > 0 && (l.OpenNextAt%t.BossEvery != 0 || l.OpenNextAt > t.StagesPerLayer) {
				lo.failField("open_next_at", "必須是本層的 BOSS 關")
			}
		}
		lo.done()
		t.Layers = append(t.Layers, l)
	}
	return t
}

// parseRotation 讀取敵人輪替表：每一項是一關的怪物清單。
func parseRotation(o *object, key string, c *Content) [][]string {
	list := o.list(key)
	if list != nil && len(list) == 0 {
		o.failField(key, "至少需要一組敵人")
	}
	var out [][]string
	for _, e := range list {
		g := e.object()
		if g == nil {
			out = append(out, nil)
			continue
		}
		var ids []string
		monsters := g.list("monsters")
		if monsters != nil && len(monsters) == 0 {
			g.failField("monsters", "至少需要一隻怪物")
		}
		for _, m := range monsters {
			id := m.str()
			if _, ok := c.Monsters[id]; id != "" && !ok {
				m.fail("找不到怪物 %q", id)
			}
			ids = append(ids, id)
		}
		g.done()
		out = append(out, ids)
	}
	return out
}
