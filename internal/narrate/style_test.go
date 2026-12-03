package narrate

import (
	"os"
	"strings"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

// 追加的風格（CBT-21）每個句型鍵都有自己的句子，且保留混合風格的數值欄位。
func TestExtraStyles(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	mixed := c.Styles[content.StyleMixed]
	for _, id := range []string{"novel", "live"} {
		style, ok := c.Styles[id]
		if !ok {
			t.Fatalf("缺少風格 %s", id)
		}
		for _, key := range content.TemplateKeys {
			if strings.HasPrefix(key, "label_") {
				continue
			}
			lines := style.Templates[key]
			if len(lines) < 2 {
				t.Errorf("%s 的 %s 只有 %d 種句型", id, key, len(lines))
			}
			for _, line := range lines {
				for _, field := range []string{"{damage}", "{heal}", "{hp}", "{max_hp}", "{marks}", "{status}", "{line}", "{part}", "{telegraph}"} {
					if strings.Contains(mixed.Templates[key][0], field) && !strings.Contains(line, field) {
						t.Errorf("%s 的 %s 缺少 %s：%s", id, key, field, line)
					}
				}
			}
		}
	}
}
