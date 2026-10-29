package serveur

import (
	"net/http"
	"os"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/statistiques"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// tableauDeBord renvoie les chiffres du mois demandé (?mois=AAAA-MM).
func (s *Serveur) tableauDeBord(w http.ResponseWriter, r *http.Request) {
	t, err := statistiques.Lire(sessionDe(r).clinique.DB, strings.TrimSpace(r.URL.Query().Get("mois")))
	if !s.resultat(w, err) {
		return
	}
	envoyer(w, t)
}

// statistiquesDuGroupe compare les sites du groupe sur le mois demandé
// (?mois=AAAA-MM) : chiffres de chaque site et total (multi-sites,
// étape 6). Sur le serveur d'un site, les autres sites sont ceux reçus à
// la dernière synchronisation ; sur le serveur en ligne (accès à distance
// du directeur), ils sont calculés sur la copie de chaque site.
func (s *Serveur) statistiquesDuGroupe(w http.ResponseWriter, r *http.Request) {
	c := sessionDe(r).clinique
	mois := strings.TrimSpace(r.URL.Query().Get("mois"))
	if !s.EnLigne {
		g, err := synchro.ChiffresDuGroupe(c.DB, mois)
		if !s.resultat(w, err) {
			return
		}
		envoyer(w, g)
		return
	}
	ici, err := statistiques.Resumer(c.DB, mois)
	if !s.resultat(w, err) {
		return
	}
	g := &synchro.ChiffresGroupe{Mois: ici.Mois, Sites: []synchro.ChiffresSite{}}
	ab, err := s.Plateforme.LireAbonnement(c.Code)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	if ab.GroupeID == nil {
		envoyer(w, g)
		return
	}
	gr, err := s.Plateforme.LireGroupe(*ab.GroupeID)
	if err != nil {
		erreurInterne(w, err)
		return
	}
	g.Groupe = gr.Nom
	for _, code := range gr.Sites {
		if _, err := os.Stat(s.Cliniques.Chemin(code)); err != nil {
			continue // ce site n'a encore rien envoyé
		}
		copie, site, err := s.siteDuGroupe(code)
		if err != nil {
			erreurInterne(w, err)
			return
		}
		l := synchro.ChiffresSite{Code: code, Nom: site.Nom, Marque: site.Marque, Ici: code == c.Code, CopieDu: site.CopieDu}
		if l.Ici {
			l.Chiffres = ici
		} else if l.Chiffres, err = statistiques.Resumer(copie.DB, g.Mois); err != nil {
			erreurInterne(w, err)
			return
		}
		g.Sites = append(g.Sites, l)
	}
	g.Totaliser()
	envoyer(w, g)
}
