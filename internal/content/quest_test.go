package content

import (
	"strings"
	"testing"
)

func TestLoadEventsAndQuests(t *testing.T) {
	tests := []struct {
		name, file, body, want string // want 空字串代表可以載入
	}{
		{"事件與任務", "quests/q.yaml", "- id: a\n  name: 甲\n  category: guide\n  description: 說明\n  goal: {type: kill, target: wolf, count: 1}\n  reward: {coins: 1}\n", ""},
		{"未知事件種類", "events/e.yaml", "- id: x\n  name: 甲\n  kind: nope\n  weight: 1\n  line: 句\n", "未知的事件種類"},
		{"寶箱下限過高", "events/e.yaml", "- id: x\n  name: 甲\n  kind: chest\n  weight: 1\n  line: 句\n  coins: {min: 5, max: 1}\n  drops: []\n", "不可高於上限"},
		{"前置在後面", "quests/q.yaml", "- id: a\n  name: 甲\n  category: guide\n  description: 說明\n  requires: [b]\n  goal: {type: allocate, count: 1}\n  reward: {coins: 1}\n", "找不到前面的任務"},
		{"目標不存在", "quests/q.yaml", "- id: a\n  name: 甲\n  category: hunt\n  description: 說明\n  goal: {type: kill, target: dragon, count: 1}\n  reward: {coins: 1}\n", "找不到目標"},
		{"繳交非素材", "quests/q.yaml", "- id: a\n  name: 甲\n  category: gather\n  description: 說明\n  goal: {type: deliver, target: blade, count: 1}\n  reward: {coins: 1}\n", "找不到目標"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(testFS(map[string]string{tt.file: tt.body}))
			if tt.want == "" {
				if err != nil {
					t.Fatalf("Load: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("Load = %v，want 含 %q", err, tt.want)
			}
		})
	}
}
