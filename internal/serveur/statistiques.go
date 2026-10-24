package serveur

import (
	"net/http"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/statistiques"
)

// tableauDeBord renvoie les chiffres du mois demandé (?mois=AAAA-MM).
func (s *Serveur) tableauDeBord(w http.ResponseWriter, r *http.Request) {
	t, err := statistiques.Lire(sessionDe(r).clinique.DB, strings.TrimSpace(r.URL.Query().Get("mois")))
	if !s.resultat(w, err) {
		return
	}
	envoyer(w, t)
}
