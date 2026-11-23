package serveur

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/auth"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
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
	// Les essais de connexion ne partent jamais, ni la caisse. (Depuis
	// l'étape 7, l'empreinte du mot de passe part, pour le compte unique.)
	var n int
	ts2.DB.QueryRow(`SELECT count(*) FROM partage_lignes WHERE donnees LIKE '%echecs_connexion%' OR donnees LIKE '%bloque_jusqua%'`).Scan(&n)
	if n != 0 {
		t.Fatal("essais de connexion envoyés à un autre site")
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

// Multi-sites, étape 4 : Tshiamala 2 ouvre chez elle le dossier d'une
// patiente de Tshiamala ; les deux sites le modifient sans se voir, puis
// tout se rejoint (la modification la plus récente gagne, information par
// information).
func TestDossierModifieDansDeuxSites(t *testing.T) {
	local, _, _ := serveurDeTest(t, false)
	_, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
	var g map[string]any
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/groupes",
		map[string]any{"nom": "Tshiamala", "prix": 100, "devise": "USD"}, &g)
	for code, nom := range map[string]string{"ts1": "Clinique Tshiamala", "ts2": "Tshiamala 2"} {
		c, err := local.Cliniques.Creer(code, nom)
		if err != nil {
			t.Fatal(err)
		}
		c.DB.Exec(`UPDATE clinique SET marque_site = ?`, strings.ToUpper(code))
		var ab map[string]string
		envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements", map[string]string{"code": code, "nom": nom}, &ab)
		if err := synchro.Lier(c.DB, code, srvEnLigne.URL, ab["cle"]); err != nil {
			t.Fatal(err)
		}
		envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/abonnements/"+code+"/groupe", map[string]any{"groupe": g["id"]}, nil)
	}
	ts1, _ := local.Cliniques.Ouvrir("ts1")
	ts2, _ := local.Cliniques.Ouvrir("ts2")
	p, err := patients.Creer(ts1.DB, patients.Identite{Nom: "Kabeya", Prenom: "Aline", Sexe: "F", Telephone1: "0811111111"}, "accueil", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := patients.EnregistrerInfosMedicales(ts1.DB, p.ID, patients.InfosMedicales{GroupeSanguin: "O+", AntecedentsMedicaux: "Asthme"}, "medecin"); err != nil {
		t.Fatal(err)
	}
	synchroniser := func() {
		for range 2 {
			local.Synchroniser(context.Background())
		}
	}
	synchroniser()

	// À Tshiamala 2, l'accueil la trouve dans le groupe et ouvre son dossier.
	l, err := synchro.ChercherDansLeGroupe(ts2.DB, "kabeya")
	if err != nil || len(l) != 1 || l[0].Numero != p.Numero || l[0].SiteNom != "Clinique Tshiamala" {
		t.Fatalf("recherche dans le groupe : %+v %v", l, err)
	}
	id2, err := synchro.Reprendre(ts2.DB, l[0].Site, l[0].Ligne, "accueil2")
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := synchro.Reprendre(ts2.DB, l[0].Site, l[0].Ligne, "accueil2"); again != id2 {
		t.Fatal("dossier ouvert deux fois")
	}
	copie, _ := patients.Lire(ts2.DB, id2)
	med, _ := patients.LireInfosMedicales(ts2.DB, id2)
	if copie.Numero != p.Numero || copie.Telephone1 != "0811111111" || med.AntecedentsMedicaux != "Asthme" || med.GroupeSanguin != "O+" {
		t.Fatalf("copie : %+v %+v", copie, med)
	}
	if r, _ := patients.Chercher(ts2.DB, "kabeya", false); len(r) != 1 {
		t.Fatalf("recherche habituelle à Tshiamala 2 : %+v", r)
	}
	if l, _ := synchro.ChercherDansLeGroupe(ts2.DB, "kabeya"); len(l) != 0 {
		t.Fatalf("dossier déjà ouvert encore proposé : %+v", l)
	}
	synchroniser()

	// Sans se voir : Tshiamala change le téléphone et les antécédents,
	// puis Tshiamala 2 change le téléphone et la profession.
	modifier := func(db *sql.DB, id int64, f func(*patients.Identite)) {
		q, _ := patients.Lire(db, id)
		f(&q.Identite)
		if err := patients.Modifier(db, id, q.Identite); err != nil {
			t.Fatal(err)
		}
	}
	modifier(ts1.DB, p.ID, func(i *patients.Identite) { i.Telephone1 = "0822222222" })
	patients.EnregistrerInfosMedicales(ts1.DB, p.ID, patients.InfosMedicales{GroupeSanguin: "O+", AntecedentsMedicaux: "Asthme, diabète"}, "medecin")
	time.Sleep(5 * time.Millisecond)
	modifier(ts2.DB, id2, func(i *patients.Identite) { i.Telephone1 = "0833333333"; i.Profession = "Enseignante" })
	synchroniser()

	for _, site := range []struct {
		db *sql.DB
		id int64
	}{{ts1.DB, p.ID}, {ts2.DB, id2}} {
		q, _ := patients.Lire(site.db, site.id)
		m, _ := patients.LireInfosMedicales(site.db, site.id)
		if q.Telephone1 != "0833333333" || q.Profession != "ENSEIGNANTE" || m.AntecedentsMedicaux != "Asthme, diabète" || q.Nom != "KABEYA" && q.Nom != "Kabeya" {
			t.Fatalf("dossier après fusion : %+v %+v", q.Identite, m)
		}
	}
	// La recherche suit le nouveau téléphone, et l'ancien est au journal.
	if r, _ := patients.Chercher(ts1.DB, "0833333333", false); len(r) != 1 {
		t.Fatalf("recherche par le nouveau téléphone : %+v", r)
	}
	var details string
	// Une ligne par champ fusionné, dans un ordre qui peut varier.
	ts1.DB.QueryRow(`SELECT group_concat(details, ' | ') FROM journal_audit WHERE action = 'fusion_dossier' AND cible = ?`, p.Numero).Scan(&details)
	if !strings.Contains(details, "0822222222") || !strings.Contains(details, "0833333333") {
		t.Fatalf("journal de la fusion : %q", details)
	}
	// Une fois rejoints, plus rien ne bouge.
	var avant, apres int
	ts1.DB.QueryRow(`SELECT count(*) FROM journal_audit WHERE action = 'fusion_dossier'`).Scan(&avant)
	synchroniser()
	ts1.DB.QueryRow(`SELECT count(*) FROM journal_audit WHERE action = 'fusion_dossier'`).Scan(&apres)
	if avant != apres {
		t.Fatalf("fusion qui recommence : %d puis %d", avant, apres)
	}
}

// groupeDeTest prépare deux sites d'un même groupe, TS1 et TS2, reliés
// au même serveur en ligne, et renvoie de quoi les synchroniser.
func groupeDeTest(t *testing.T) (ts1, ts2 *sql.DB, synchroniser func()) {
	t.Helper()
	_, ts1, ts2, synchroniser = groupeEnLigneDeTest(t)
	return
}

// groupeEnLigneDeTest est groupeDeTest, avec aussi le serveur en ligne.
func groupeEnLigneDeTest(t *testing.T) (enLigne *Serveur, ts1, ts2 *sql.DB, synchroniser func()) {
	t.Helper()
	local, _, _ := serveurDeTest(t, false)
	enLigne, srvEnLigne, adminEnLigne := serveurDeTest(t, true)
	var g map[string]any
	envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/groupes",
		map[string]any{"nom": "Tshiamala", "prix": 100, "devise": "USD"}, &g)
	dbs := map[string]*sql.DB{}
	for code, nom := range map[string]string{"ts1": "Clinique Tshiamala", "ts2": "Tshiamala 2"} {
		c, err := local.Cliniques.Creer(code, nom)
		if err != nil {
			t.Fatal(err)
		}
		c.DB.Exec(`UPDATE clinique SET marque_site = ?`, strings.ToUpper(code))
		var ab map[string]string
		envoyerJSON(t, adminEnLigne, "POST", srvEnLigne.URL+"/api/admin/abonnements", map[string]string{"code": code, "nom": nom}, &ab)
		if err := synchro.Lier(c.DB, code, srvEnLigne.URL, ab["cle"]); err != nil {
			t.Fatal(err)
		}
		envoyerJSON(t, adminEnLigne, "PUT", srvEnLigne.URL+"/api/admin/abonnements/"+code+"/groupe", map[string]any{"groupe": g["id"]}, nil)
		dbs[code] = c.DB
	}
	return enLigne, dbs["ts1"], dbs["ts2"], func() {
		for range 2 {
			local.Synchroniser(context.Background())
		}
	}
}

// Multi-sites, étape 5 : à Tshiamala 2, le dossier montre ce que
// Tshiamala a fait (consultation, ordonnance, résultat validé, allergie),
// et dit où il a été créé.
func TestDossierVuDuGroupe(t *testing.T) {
	ts1, ts2, synchroniser := groupeDeTest(t)
	p, err := patients.Creer(ts1, patients.Identite{Nom: "Mbuyi", Prenom: "Paul", Sexe: "M"}, "accueil", true)
	if err != nil {
		t.Fatal(err)
	}
	maintenant := time.Now().UTC().Format(time.RFC3339)
	for _, q := range []string{
		`INSERT INTO utilisateurs (id, identifiant, nom_complet, role, mot_de_passe_hash, cree_le) VALUES (50, 'dr', 'Dr Ilunga', 'medecin', 'x', '2026-10-29')`,
		`INSERT INTO consultations (id, patient_id, medecin_id, statut, plainte, commence_le, modifie_le) VALUES (7, ` + strconv.FormatInt(p.ID, 10) + `, 50, 'cloturee', 'Fièvre', '` + maintenant + `', '` + maintenant + `')`,
		`INSERT INTO diagnostics (consultation_id, code, libelle, principal, ordre) VALUES (7, 'B54', 'Paludisme', 1, 1)`,
		`INSERT INTO ordonnances (id, consultation_id, patient_id, medecin_id, statut, cree_le) VALUES (3, 7, ` + strconv.FormatInt(p.ID, 10) + `, 50, 'a_delivrer', '` + maintenant + `')`,
		`INSERT INTO lignes_ordonnance (ordonnance_id, libelle, posologie, duree, ordre) VALUES (3, 'Artéméther', '2 cp matin et soir', '3 jours', 1)`,
		`INSERT INTO allergies (patient_id, substance, gravite, cree_le, cree_par) VALUES (` + strconv.FormatInt(p.ID, 10) + `, 'Pénicilline', 'severe', '` + maintenant + `', 'dr')`,
		`INSERT INTO demandes_examens (id, consultation_id, patient_id, type, libelle, demande_le, demande_par) VALUES (9, 7, ` + strconv.FormatInt(p.ID, 10) + `, 'labo', 'Goutte épaisse', '` + maintenant + `', 'dr')`,
		`INSERT INTO analyses (id, demande_id, numero, etat, pris_le, pris_par, valide_le) VALUES (4, 9, 'TS1-L26-0001', 'valide', '` + maintenant + `', 'labo', '` + maintenant + `')`,
		`INSERT INTO resultats (analyse_id, parametre, valeur, anormal, ordre) VALUES (4, 'Plasmodium', 'Positif', 'anormal', 1)`,
	} {
		if _, err := ts1.Exec(q); err != nil {
			t.Fatalf("%s : %v", q, err)
		}
	}
	synchroniser()
	l, _ := synchro.ChercherDansLeGroupe(ts2, "mbuyi")
	if len(l) != 1 {
		t.Fatalf("recherche : %+v", l)
	}
	if _, err := synchro.Reprendre(ts2, l[0].Site, l[0].Ligne, "accueil2"); err != nil {
		t.Fatal(err)
	}
	if o := synchro.SiteDOrigine(ts2, p.Numero); o != "Clinique Tshiamala" {
		t.Fatalf("site d'origine : %q", o)
	}
	if o := synchro.SiteDOrigine(ts1, p.Numero); o != "" {
		t.Fatalf("site d'origine vu de chez lui : %q", o)
	}
	sites, err := synchro.DossierDuGroupe(ts2, p.Numero)
	if err != nil || len(sites) != 1 {
		t.Fatalf("dossier du groupe : %+v %v", sites, err)
	}
	s := sites[0]
	if s.Nom != "Clinique Tshiamala" || len(s.Consultations) != 1 || len(s.Allergies) != 1 || len(s.Examens) != 1 {
		t.Fatalf("site : %+v", s)
	}
	c := s.Consultations[0]
	if c.Medecin != "Dr Ilunga" || c.Plainte != "Fièvre" || len(c.Diagnostics) != 1 || c.Diagnostics[0].Code != "B54" ||
		len(c.Ordonnance) != 1 || c.Ordonnance[0].Libelle != "Artéméther" {
		t.Fatalf("consultation : %+v", c)
	}
	if e := s.Examens[0]; e.Libelle != "Goutte épaisse" || len(e.Resultats) != 1 || e.Resultats[0].Valeur != "Positif" {
		t.Fatalf("examen : %+v", e)
	}
	if s.Allergies[0].Substance != "Pénicilline" {
		t.Fatalf("allergie : %+v", s.Allergies)
	}
}

// Multi-sites, étape 6 : le directeur voit les chiffres de chaque site du
// groupe et le total, sur le serveur de son site comme à distance.
func TestStatistiquesDuGroupe(t *testing.T) {
	enLigne, ts1, ts2, synchroniser := groupeEnLigneDeTest(t)
	maintenant := time.Now().UTC().Format(time.RFC3339)
	for db, n := range map[*sql.DB]int{ts1: 2, ts2: 1} {
		p, err := patients.Creer(db, patients.Identite{Nom: "Kabeya", Prenom: "Aline", Sexe: "F"}, "accueil", true)
		if err != nil {
			t.Fatal(err)
		}
		db.Exec(`INSERT INTO utilisateurs (id, identifiant, nom_complet, role, mot_de_passe_hash, cree_le) VALUES (50, 'dr', 'Dr Ilunga', 'medecin', 'x', '2026-10-29')`)
		for i := range n {
			if _, err := db.Exec(`INSERT INTO consultations (id, patient_id, medecin_id, statut, plainte, commence_le, modifie_le) VALUES (?, ?, 50, 'cloturee', 'Toux', ?, ?)`,
				10+i, p.ID, maintenant, maintenant); err != nil {
				t.Fatal(err)
			}
		}
	}
	synchroniser()

	type reponse struct {
		Groupe string `json:"groupe"`
		Sites  []struct {
			Nom      string `json:"nom"`
			Ici      bool   `json:"ici"`
			CopieDu  string `json:"copieDu"`
			Chiffres *struct {
				Consultations int64  `json:"consultations"`
				Nouveaux      int64  `json:"nouveaux"`
				Monnaie       string `json:"monnaie"`
			} `json:"chiffres"`
		} `json:"sites"`
		Total struct {
			Consultations int64 `json:"consultations"`
			Nouveaux      int64 `json:"nouveaux"`
		} `json:"total"`
	}
	verifier := func(quoi string, g reponse, ici string) {
		t.Helper()
		if g.Groupe != "Tshiamala" || len(g.Sites) != 2 || g.Total.Consultations != 3 || g.Total.Nouveaux != 2 {
			t.Fatalf("%s : %+v", quoi, g)
		}
		for _, s := range g.Sites {
			attendu := map[string]int64{"Clinique Tshiamala": 2, "Tshiamala 2": 1}[s.Nom]
			if s.Chiffres == nil || s.Chiffres.Consultations != attendu || s.Ici != (s.Nom == ici) {
				t.Fatalf("%s, site %s : %+v", quoi, s.Nom, s)
			}
			if !s.Ici && s.CopieDu == "" {
				t.Fatalf("%s, site %s sans date de copie", quoi, s.Nom)
			}
		}
	}

	// Sur le serveur de Tshiamala 2 : ses chiffres du moment, ceux reçus de Tshiamala.
	g, err := synchro.ChiffresDuGroupe(ts2, "")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(g)
	var r reponse
	json.Unmarshal(b, &r)
	verifier("serveur du site", r, "Tshiamala 2")

	// Sur le serveur en ligne, pour le directeur de Tshiamala à distance.
	copie, err := enLigne.Cliniques.Copie("ts1")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/api/statistiques/groupe", nil)
	req = req.WithContext(context.WithValue(req.Context(), cleContexte{}, &session{clinique: copie}))
	rec := httptest.NewRecorder()
	enLigne.statistiquesDuGroupe(rec, req)
	r = reponse{}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("en ligne : %d %s", rec.Code, rec.Body)
	}
	verifier("serveur en ligne", r, "Clinique Tshiamala")
}

// Multi-sites, étape 7 : un seul compte par personne pour le groupe. Le
// compte créé à Tshiamala est ouvert à Tshiamala 2 avec le même mot de
// passe ; un mot de passe changé dans un site vaut ensuite partout.
func TestCompteUniqueDuGroupe(t *testing.T) {
	ts1, ts2, synchroniser := groupeDeTest(t)
	id1, err := auth.CreerUtilisateur(ts1, "dr.ilunga", "Dr Ilunga Mbayo", roles.Medecin, "ilunga2026")
	if err != nil {
		t.Fatal(err)
	}
	// Deux personnes différentes avec le même identifiant, une dans chaque site.
	auth.CreerUtilisateur(ts1, "caisse", "B. Kalala", roles.Caissier, "kalala2026")
	auth.CreerUtilisateur(ts2, "caisse", "M. Ngoy", roles.Caissier, "ngoy20266")
	synchroniser()

	l, err := synchro.PersonnelDuGroupe(ts2)
	if err != nil {
		t.Fatal(err)
	}
	var ilunga, caisse *synchro.CompteDuGroupe
	for i := range l {
		switch l[i].Identifiant {
		case "dr.ilunga":
			ilunga = &l[i]
		case "caisse":
			caisse = &l[i]
		}
	}
	if ilunga == nil || caisse == nil || ilunga.SiteNom != "Clinique Tshiamala" || ilunga.IdentifiantPris || !caisse.IdentifiantPris {
		t.Fatalf("personnel du groupe : %+v", l)
	}
	if _, err := synchro.DonnerAcces(ts2, caisse.Site, caisse.Ligne, roles.Caissier, "directeur"); !errors.Is(err, synchro.ErrIdentifiantPris) {
		t.Fatalf("identifiant pris : %v", err)
	}
	id2, err := synchro.DonnerAcces(ts2, ilunga.Site, ilunga.Ligne, roles.Medecin, "directeur")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Authentifier(ts2, "dr.ilunga", "ilunga2026"); err != nil {
		t.Fatalf("même mot de passe à Tshiamala 2 : %v", err)
	}
	if l, _ := synchro.PersonnelDuGroupe(ts2); len(l) != 1 {
		t.Fatalf("compte encore proposé après l'accès : %+v", l)
	}

	// Mot de passe changé à Tshiamala 2 : il vaut aussi à Tshiamala, dont
	// les sessions ouvertes sont fermées.
	jeton, _ := auth.OuvrirSession(ts1, id1)
	if err := auth.ChangerMotDePasse(ts2, id2, "nouveau2027"); err != nil {
		t.Fatal(err)
	}
	synchroniser()
	if _, err := auth.Authentifier(ts1, "dr.ilunga", "nouveau2027"); err != nil {
		t.Fatalf("nouveau mot de passe à Tshiamala : %v", err)
	}
	if _, err := auth.Authentifier(ts1, "dr.ilunga", "ilunga2026"); err == nil {
		t.Fatal("ancien mot de passe encore accepté")
	}
	if _, err := auth.Session(ts1, jeton); err == nil {
		t.Fatal("session ouverte avec l'ancien mot de passe")
	}
	// Et dans l'autre sens.
	auth.ChangerMotDePasse(ts1, id1, "retour2028")
	synchroniser()
	if _, err := auth.Authentifier(ts2, "dr.ilunga", "retour2028"); err != nil {
		t.Fatalf("retour du mot de passe à Tshiamala 2 : %v", err)
	}
	// Les comptes non reliés ne bougent pas.
	if _, err := auth.Authentifier(ts2, "caisse", "ngoy20266"); err != nil {
		t.Fatalf("caissier de Tshiamala 2 touché : %v", err)
	}
}
