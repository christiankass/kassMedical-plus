package serveur

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Multi-sites, étape 3 : un patient créé à Tshiamala apparaît à
// Tshiamala 2, et pas dans une clinique hors du groupe.
func TestPartageEntreSitesDuGroupe(t *testing.T) {
	local, _, _ := serveurDeTest(t, false)
	_, srvEnLigne, adminEnLigne := serveurDeTest(t, true)

	sites := map[string]string{"ts1": "Clinique Tshiamala", "ts2": "Tshiamala 2", "autre": "Clinique Autre"}
	for code, nom := range sites {
		c, err := local.Cliniques.Creer(code, nom)
		if err != nil {
			t.Fatal(err)
		}
		var ab map[string]string
		if st := envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements",
			map[string]string{"code": code, "nom": nom}, &ab); st != http.StatusCreated {
			t.Fatalf("abonnement %s : %d", code, st)
		}
		if err := synchro.Lier(c.DB, code, srvEnLigne.URL, ab["cle"]); err != nil {
			t.Fatal(err)
		}
	}
	ts1, _ := local.Cliniques.Ouvrir("ts1")
	ts2, _ := local.Cliniques.Ouvrir("ts2")
	autre, _ := local.Cliniques.Ouvrir("autre")
	ts1.DB.Exec(`UPDATE clinique SET marque_site = 'TS1'`)
	p, err := patients.Creer(ts1.DB, patients.Identite{Nom: "Kabeya", Prenom: "Aline", Sexe: "F"}, "test", true)
	if err != nil {
		t.Fatal(err)
	}
	ts1.DB.Exec(`INSERT INTO utilisateurs (identifiant, nom_complet, role, mot_de_passe_hash, cree_le)
		VALUES ('medecin', 'Dr Ilunga', 'medecin', 'secret-a-ne-pas-partager', '2026-10-29')`)

	var g map[string]any
	if st := envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/groupes",
		map[string]any{"nom": "Tshiamala", "prix": 100, "devise": "USD"}, &g); st != http.StatusCreated {
		t.Fatalf("groupe : %d %v", st, g)
	}
	id := int64(g["id"].(float64))
	for _, code := range []string{"ts1", "ts2"} {
		if st := envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/abonnements/"+code+"/groupe",
			map[string]any{"groupe": id}, nil); st != http.StatusOK {
			t.Fatalf("rangement de %s : %d", code, st)
		}
	}

	// Deux passages : chaque site envoie, puis reçoit ce que les autres
	// ont déjà envoyé.
	local.Synchroniser(context.Background())
	local.Synchroniser(context.Background())

	e, err := synchro.LireEtat(ts2.DB)
	if err != nil {
		t.Fatal(err)
	}
	if e.Groupe != "Tshiamala" || len(e.Sites) != 1 || e.Sites[0].Code != "ts1" || e.Sites[0].Marque != "TS1" || e.Sites[0].Patients != 1 {
		t.Fatalf("état de Tshiamala 2 : %+v (erreur %q)", e.Sites, e.DerniereErreur)
	}
	var donnees string
	if err := ts2.DB.QueryRow(`SELECT donnees FROM partage_lignes WHERE site = 'ts1' AND tableau = 'patients' AND ligne = ?`, p.ID).Scan(&donnees); err != nil {
		t.Fatal(err)
	}
	var l struct {
		C []string          `json:"c"`
		V []json.RawMessage `json:"v"`
	}
	json.Unmarshal([]byte(donnees), &l)
	trouve := false
	for i, c := range l.C {
		if c == "numero" && string(l.V[i]) == `"`+p.Numero+`"` {
			trouve = true
		}
	}
	if !trouve {
		t.Fatalf("numéro du patient absent : %s", donnees)
	}
	// Les mots de passe ne partent jamais, ni la caisse.
	var n int
	ts2.DB.QueryRow(`SELECT count(*) FROM partage_lignes WHERE donnees LIKE '%secret-a-ne-pas-partager%'`).Scan(&n)
	if n != 0 {
		t.Fatal("mot de passe envoyé à un autre site")
	}
	ts2.DB.QueryRow(`SELECT count(*) FROM partage_lignes WHERE tableau IN ('factures', 'produits', 'lots', 'clinique')`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d lignes hors dossier médical partagées", n)
	}
	// Les lignes reçues ne repartent pas vers le serveur en ligne.
	ts2.DB.QueryRow(`SELECT count(*) FROM synchro_journal WHERE tableau LIKE 'partage%'`).Scan(&n)
	if n != 0 {
		t.Fatal("lignes reçues notées pour l'envoi")
	}
	// Hors du groupe : rien.
	if e, _ := synchro.LireEtat(autre.DB); len(e.Sites) != 0 || e.Groupe != "" {
		t.Fatalf("clinique hors groupe : %+v", e)
	}

	// Une modification, puis un effacement, suivent.
	ts1.DB.Exec(`UPDATE patients SET telephone1 = '0812345678' WHERE id = ?`, p.ID)
	local.Synchroniser(context.Background())
	ts2.DB.QueryRow(`SELECT donnees FROM partage_lignes WHERE site = 'ts1' AND tableau = 'patients' AND ligne = ?`, p.ID).Scan(&donnees)
	if !json.Valid([]byte(donnees)) || !strings.Contains(donnees, "0812345678") {
		t.Fatalf("modification non reçue : %s", donnees)
	}

	// Tshiamala 2 quitte le groupe : ce qu'elle avait reçu disparaît.
	envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/abonnements/ts2/groupe", map[string]any{"groupe": nil}, nil)
	local.Synchroniser(context.Background())
	ts2.DB.QueryRow(`SELECT count(*) FROM partage_lignes`).Scan(&n)
	if e, _ := synchro.LireEtat(ts2.DB); n != 0 || len(e.Sites) != 0 {
		t.Fatalf("après la sortie du groupe : %d lignes, %+v", n, e.Sites)
	}
}
