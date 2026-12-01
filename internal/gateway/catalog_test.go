package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/s9891326/swordspire/internal/content"
)

func TestServeCatalog(t *testing.T) {
	c, err := content.Load(os.DirFS("../../content"))
	if err != nil {
		t.Fatal(err)
	}
	g := New(c, newFakeAuth(), newFakeCharacters(c), Options{})
	t.Cleanup(g.Close)

	rec := httptest.NewRecorder()
	g.ServeCatalog(rec, httptest.NewRequest(http.MethodGet, "/api/battle/options", nil))

	var got catalog
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.TickMS != 100 {
		t.Errorf("tick_ms = %d，應為 100", got.TickMS)
	}
	if len(got.Weapons) != len(c.Weapons) || len(got.Styles) != len(c.Styles) {
		t.Fatalf("武器 %d、風格 %d，應為 %d、%d", len(got.Weapons), len(got.Styles), len(c.Weapons), len(c.Styles))
	}
	for _, w := range got.Weapons {
		if w.Name != c.Weapons[w.ID].Name || w.Name == "" {
			t.Errorf("武器 %q 名稱 = %q", w.ID, w.Name)
		}
	}
}
