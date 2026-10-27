package serveur

import (
	"net/http"
	"testing"
)

// TestGroupesDeSites : l'administrateur réunit les sites d'un propriétaire
// dans un groupe, avec un seul prix, et peut suspendre tout le groupe.
func TestGroupesDeSites(t *testing.T) {
	_, srv, admin := serveurDeTest(t, true)
	for _, c := range [][2]string{{"ts2026", "Clinique Tshiamala"}, {"ts2027", "Tshiamala 2"}, {"bb4827", "Bon Berger"}} {
		if st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/abonnements",
			map[string]string{"code": c[0], "nom": c[1]}, nil); st != http.StatusCreated {
			t.Fatalf("abonnement %s : %d", c[0], st)
		}
	}

	type groupe struct {
		ID     int64    `json:"id"`
		Nom    string   `json:"nom"`
		Prix   int64    `json:"prix"`
		Devise string   `json:"devise"`
		Sites  []string `json:"sites"`
	}
	var g groupe
	if st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/groupes",
		map[string]any{"nom": "Tshiamala", "prix": 400, "devise": "usd"}, &g); st != http.StatusCreated {
		t.Fatalf("création du groupe : %d", st)
	}
	if g.Devise != "USD" || g.Prix != 400 {
		t.Fatalf("groupe : %+v", g)
	}
	if st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/groupes",
		map[string]any{"nom": "tshiamala", "prix": 1, "devise": "USD"}, nil); st != http.StatusConflict {
		t.Fatalf("nom en double : %d", st)
	}
	if st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/groupes",
		map[string]any{"nom": "Autre", "prix": 1, "devise": "FCFA"}, nil); st != http.StatusBadRequest {
		t.Fatalf("devise inconnue : %d", st)
	}

	for _, code := range []string{"ts2026", "ts2027"} {
		if st := envoyerJSON(t, admin, "PUT", srv.URL+"/api/admin/abonnements/"+code+"/groupe",
			map[string]any{"groupe": g.ID}, nil); st != http.StatusOK {
			t.Fatalf("rangement de %s : %d", code, st)
		}
	}
	if st := envoyerJSON(t, admin, "PUT", srv.URL+"/api/admin/abonnements/bb4827/groupe",
		map[string]any{"groupe": 999}, nil); st != http.StatusNotFound {
		t.Fatalf("groupe inconnu : %d", st)
	}
	var l []groupe
	envoyerJSON(t, admin, "GET", srv.URL+"/api/admin/groupes", nil, &l)
	if len(l) != 1 || len(l[0].Sites) != 2 {
		t.Fatalf("groupes : %+v", l)
	}

	// Le prix change ; le groupe garde ses sites.
	if st := envoyerJSON(t, admin, "PUT", srv.URL+"/api/admin/groupes/"+itoa(g.ID),
		map[string]any{"nom": "Groupe Tshiamala", "prix": 450, "devise": "USD"}, &g); st != http.StatusOK || g.Prix != 450 || len(g.Sites) != 2 {
		t.Fatalf("modification : %d %+v", st, g)
	}

	// Suspendre le groupe suspend ses deux sites, pas les autres.
	if st := envoyerJSON(t, admin, "POST", srv.URL+"/api/admin/groupes/"+itoa(g.ID)+"/suspension",
		map[string]any{"suspendue": true, "motif": "Abonnement du groupe non réglé"}, nil); st != http.StatusNoContent {
		t.Fatalf("suspension du groupe : %d", st)
	}
	var fiches []struct {
		Code      string `json:"code"`
		Suspendue bool   `json:"suspendue"`
		GroupeID  *int64 `json:"groupeId"`
	}
	envoyerJSON(t, admin, "GET", srv.URL+"/api/admin/abonnements", nil, &fiches)
	for _, f := range fiches {
		dansGroupe := f.Code != "bb4827"
		if f.Suspendue != dansGroupe || (f.GroupeID != nil) != dansGroupe {
			t.Fatalf("fiche %s : %+v", f.Code, f)
		}
	}

	// Supprimer le groupe garde les abonnements.
	if st := envoyerJSON(t, admin, "DELETE", srv.URL+"/api/admin/groupes/"+itoa(g.ID), nil, nil); st != http.StatusNoContent {
		t.Fatalf("suppression : %d", st)
	}
	envoyerJSON(t, admin, "GET", srv.URL+"/api/admin/abonnements", nil, &fiches)
	if len(fiches) != 3 {
		t.Fatalf("abonnements après suppression : %+v", fiches)
	}
	for _, f := range fiches {
		if f.GroupeID != nil {
			t.Fatalf("site encore rangé : %+v", f)
		}
	}
}
