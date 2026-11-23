package serveur

import (
	"net/http/httptest"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/web"
)

// Après une mise à jour, le téléphone doit reprendre le nouvel index.html.
func TestCacheDesEcrans(t *testing.T) {
	if _, ok := web.Fichiers(); !ok {
		t.Skip("écrans non compilés")
	}
	h := ecrans()
	for chemin, attendu := range map[string]string{
		"/":                  "no-cache",
		"/index.html":        "no-cache",
		"/patient":           "no-cache",
		"/assets/inconnu.js": "no-cache", // inconnu : renvoie index.html
	} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", chemin, nil))
		if got := w.Header().Get("Cache-Control"); got != attendu {
			t.Errorf("%s : Cache-Control %q, attendu %q", chemin, got, attendu)
		}
	}
}
