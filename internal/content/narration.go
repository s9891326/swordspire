package content

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// 一定要有的戰報風格。
const (
	StyleMixed = "mixed" // 混合：預設，其他風格缺少句子時改用它
	StyleBrief = "brief" // 簡潔
)

// Style 是一種戰報風格。Templates 的鍵見 TemplateKeys，值是依序輪用的句型。
type Style struct {
	ID        string
	Name      string
	Templates map[string][]string
}

// TemplateKeys 是戰報模板的所有鍵；label_ 開頭的是填進句子的詞彙。
var TemplateKeys = []string{
	"attack_start", "telegraph", "feinted", "shifted", "block_start",
	"hit", "hit_blocked", "missed", "missed_area", "dodged", "parried", "broken", "switched", "interrupted",
	"guard_released", "guard_broken", "defeated", "item_start", "item_heal", "item_revive", "revived", "mode_changed", "phase_change", "enrage", "part_broken", "summoned", "part_summoned", "fled", "last_hit", "combo_start", "status_applied", "status_damage", "status_cured", "status_expired", "status_woken", "weapon_broken", "victory", "wipe",
	"stage_chest", "stage_spring", "stage_trap", "stage_start",
	"label_basic_attack", "label_area", "label_critical", "label_weakness", "label_switch",
	"label_status_poison", "label_status_bleed", "label_status_paralysis", "label_status_stun",
}

// Placeholders 是句型中可用的代換欄位，在句型裡寫成 {actor} 的形式。
var Placeholders = []string{"actor", "target", "skill", "motion", "damage", "heal", "hp", "max_hp", "telegraph", "line", "marks", "part", "status", "layer", "stage"}

// mixedVariants 是混合風格每種事件至少要有的句型數。
const mixedVariants = 3

var placeholderPattern = regexp.MustCompile(`\{[^{}]*\}`)

func parseStyle(o *object, id string) Style {
	s := Style{ID: id, Name: o.str("name"), Templates: map[string][]string{}}
	t := o.object("templates")
	if t == nil {
		return s
	}
	defer t.done()
	for _, key := range TemplateKeys {
		// 只有混合風格必須齊全，其他風格缺少的鍵由混合風格補上。
		if !t.has(key) && id != StyleMixed {
			continue
		}
		list := t.list(key)
		for _, e := range list {
			line := e.str()
			if line == "" {
				continue
			}
			for _, p := range placeholderPattern.FindAllString(line, -1) {
				if !slices.Contains(Placeholders, strings.Trim(p, "{}")) {
					e.fail("未知的代換欄位 %s", p)
				}
			}
			if slices.Contains(s.Templates[key], line) {
				e.fail("重複的句型")
			}
			s.Templates[key] = append(s.Templates[key], line)
		}
		minimum := 1
		if id == StyleMixed && !strings.HasPrefix(key, "label_") {
			minimum = mixedVariants
		}
		if list != nil && len(list) < minimum {
			t.failField(key, "至少需要 %d 種句型", minimum)
		}
	}
	return s
}

// Template 回傳 style 第 n 次（從 0 起）使用 key 時的句型，依序輪用。
// 該風格沒有這個鍵時改用混合風格；都沒有時回傳空字串。
func (c *Content) Template(style, key string, n int) string {
	list := c.Styles[style].Templates[key]
	if len(list) == 0 {
		list = c.Styles[StyleMixed].Templates[key]
	}
	if len(list) == 0 {
		return ""
	}
	return list[n%len(list)]
}

// StyleIDs 依字母順序回傳所有戰報風格的 ID。
func (c *Content) StyleIDs() []string {
	return slices.Sorted(maps.Keys(c.Styles))
}
