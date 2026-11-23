package patients

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

func base(t *testing.T) *sql.DB {
	t.Helper()
	reg, err := clinique.NouveauRegistre(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reg.Fermer)
	c, err := reg.Creer("test", "Clinique Test")
	if err != nil {
		t.Fatal(err)
	}
	return c.DB
}

func josephine() Identite {
	return Identite{Nom: "Mbuyi", PostNom: "Kalenga", Prenom: "Joséphine", Sexe: "F",
		DateNaissance: "1992-03-14", Telephone1: "+243 81 000 0001", Ville: "Kinshasa", Commune: "Gombe"}
}

func saisie(t *testing.T, err error) {
	t.Helper()
	var e ErreurSaisie
	if !errors.As(err, &e) {
		t.Fatalf("attendu une erreur de saisie, obtenu %v", err)
	}
}

func f(v float64) *float64 { return &v }

func TestNumerosSuccessifs(t *testing.T) {
	db := base(t)
	annee := time.Now().Year()
	p1, err := Creer(db, josephine(), "accueil", false)
	if err != nil {
		t.Fatal(err)
	}
	autre := Identite{Nom: "Nzuzi", Prenom: "Patrick", Sexe: "M"}
	p2, err := Creer(db, autre, "accueil", false)
	if err != nil {
		t.Fatal(err)
	}
	if p1.Numero != fmt.Sprintf("KM-%d-00001", annee) || p2.Numero != fmt.Sprintf("KM-%d-00002", annee) {
		t.Fatalf("numéros : %s, %s", p1.Numero, p2.Numero)
	}
	if p1.NomComplet() != "MBUYI KALENGA JOSÉPHINE" {
		t.Fatalf("nom complet : %q", p1.NomComplet())
	}
}

func TestSaisieInvalide(t *testing.T) {
	db := base(t)
	cas := []func(*Identite){
		func(i *Identite) { i.Nom = "  " },
		func(i *Identite) { i.Sexe = "X" },
		func(i *Identite) { i.DateNaissance = "2990-01-01" },
		func(i *Identite) { i.DateNaissance = "14/03/1992" },
		func(i *Identite) { i.Telephone2 = "appeler le soir" },
		func(i *Identite) { i.Email = "pas un mail" },
	}
	for n, modifier := range cas {
		i := josephine()
		modifier(&i)
		_, err := Creer(db, i, "accueil", false)
		if err == nil {
			t.Fatalf("cas %d accepté", n)
		}
		saisie(t, err)
	}
}

func TestDoublons(t *testing.T) {
	db := base(t)
	if _, err := Creer(db, josephine(), "accueil", false); err != nil {
		t.Fatal(err)
	}
	// Même nom (sans accent ni majuscule) et même date : doublon.
	i := josephine()
	i.Prenom, i.Nom, i.Telephone1 = "josephine", "MBUYI", ""
	_, err := Creer(db, i, "accueil", false)
	var d *ErrDoublons
	if !errors.As(err, &d) || len(d.Doublons) != 1 || d.Doublons[0].Raison != "même nom et même date de naissance" {
		t.Fatalf("doublon par nom non détecté : %v", err)
	}
	// Même téléphone écrit autrement : doublon.
	autre := Identite{Nom: "Tshibangu", Prenom: "Ruth", Sexe: "F", Telephone1: "0810000001"}
	if _, err := Creer(db, autre, "accueil", false); !errors.As(err, &d) || d.Doublons[0].Raison != "même téléphone" {
		t.Fatalf("doublon par téléphone non détecté : %v", err)
	}
	// Forcer la création.
	if _, err := Creer(db, autre, "accueil", true); err != nil {
		t.Fatal(err)
	}
	// Homonyme avec une autre date de naissance : pas un doublon.
	h := josephine()
	h.DateNaissance, h.Telephone1 = "2001-07-02", ""
	if _, err := Creer(db, h, "accueil", false); err != nil {
		t.Fatalf("homonyme refusé : %v", err)
	}
}

func TestRecherche(t *testing.T) {
	db := base(t)
	p, _ := Creer(db, josephine(), "accueil", false)
	Creer(db, Identite{Nom: "Nzuzi", Prenom: "Patrick", Sexe: "M", Telephone1: "+243 99 123 4567", NumeroFOSA: "REG-2019/77"}, "accueil", false)
	cas := map[string]int{
		"reg-2019/77":       1,
		"REG-2019":          1,
		"mbuyi":             1,
		"JOSEPHINE kalenga": 1,
		"joséph":            1,
		p.Numero:            1,
		"0810000001":        1,
		"+243 81 000":       1,
		"991234567":         1,
		"":                  2,
		"inconnu":           0,
		"%":                 0,
	}
	for q, attendu := range cas {
		res, err := Chercher(db, q, false)
		if err != nil {
			t.Fatal(err)
		}
		if len(res) != attendu {
			t.Errorf("recherche %q : %d résultats, attendu %d", q, len(res), attendu)
		}
	}
	// Un patient désactivé disparaît de la recherche courante.
	DefinirActif(db, p.ID, false)
	if res, _ := Chercher(db, "mbuyi", false); len(res) != 0 {
		t.Fatal("patient désactivé trouvé")
	}
	if res, _ := Chercher(db, "mbuyi", true); len(res) != 1 || res[0].Actif {
		t.Fatal("patient désactivé introuvable avec les inactifs")
	}
}

func TestPriseEnChargeHistorique(t *testing.T) {
	db := base(t)
	p, _ := Creer(db, josephine(), "accueil", false)
	org, err := parametres.EnregistrerOrganisme(db, parametres.Organisme{Nom: "SNCC", Type: "entreprise", TauxPriseEnCharge: 80, Actif: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := ChangerPriseEnCharge(db, p.ID, &org, "EMP-0042", "accueil"); err != nil {
		t.Fatal(err)
	}
	h, _ := PrisesEnCharge(db, p.ID)
	if len(h) != 2 || h[0].Organisme != "SNCC" || h[0].TauxPriseEnCharge != 80 || h[1].OrganismeID != nil {
		t.Fatalf("historique : %+v", h)
	}
	res, _ := Chercher(db, "mbuyi", false)
	if res[0].Organisme != "SNCC" {
		t.Fatalf("organisme dans la liste : %+v", res[0])
	}
	inconnu := int64(99)
	saisie(t, ChangerPriseEnCharge(db, p.ID, &inconnu, "", "accueil"))
}

func TestPartieMedicale(t *testing.T) {
	db := base(t)
	p, _ := Creer(db, josephine(), "accueil", false)
	if err := EnregistrerInfosMedicales(db, p.ID, InfosMedicales{GroupeSanguin: "O+", Electrophorese: "AS",
		AntecedentsMedicaux: "Paludisme grave en 2019"}, "medecin"); err != nil {
		t.Fatal(err)
	}
	saisie(t, EnregistrerInfosMedicales(db, p.ID, InfosMedicales{GroupeSanguin: "Z"}, "medecin"))
	m, _ := LireInfosMedicales(db, p.ID)
	if m.GroupeSanguin != "O+" || m.ModifiePar != "medecin" {
		t.Fatalf("infos : %+v", m)
	}
	id, err := AjouterAllergie(db, p.ID, Allergie{Substance: "Pénicilline", Reaction: "urticaire", Gravite: "severe"}, "infirmier")
	if err != nil {
		t.Fatal(err)
	}
	_, err = AjouterAllergie(db, p.ID, Allergie{Substance: "Arachide", Gravite: "grave"}, "infirmier")
	saisie(t, err)
	DefinirAllergieActive(db, p.ID, id, false)
	if a, _ := Allergies(db, p.ID); len(a) != 1 || a[0].Actif {
		t.Fatalf("allergies : %+v", a)
	}
	// Une allergie d'un autre patient ne peut pas être touchée.
	if err := DefinirAllergieActive(db, p.ID+1, id, true); !errors.Is(err, ErrIntrouvable) {
		t.Fatalf("err = %v", err)
	}
}

func TestConstantes(t *testing.T) {
	db := base(t)
	p, _ := Creer(db, josephine(), "accueil", false)
	c, err := AjouterConstantes(db, p.ID, Constantes{Temperature: f(38.6), TensionSystolique: f(128),
		TensionDiastolique: f(82), Poids: f(64), Taille: f(160), SpO2: f(97)}, "infirmier")
	if err != nil {
		t.Fatal(err)
	}
	if c.IMC == nil || *c.IMC != 25 || c.PAM == nil || *c.PAM != 97 {
		t.Fatalf("IMC %v, PAM %v", c.IMC, c.PAM)
	}
	if c.Anomalies["temperature"] != "haut" || c.Anomalies["spo2"] != "" || c.Anomalies["imc"] != "" {
		t.Fatalf("anomalies : %v", c.Anomalies)
	}
	// Sans taille, pas d'IMC.
	c2, _ := AjouterConstantes(db, p.ID, Constantes{Poids: f(63)}, "infirmier")
	if c2.IMC != nil {
		t.Fatal("IMC calculé sans taille")
	}
	// Valeurs impossibles refusées.
	for _, mauvais := range []Constantes{
		{},
		{Temperature: f(386)},
		{TensionSystolique: f(120)},
		{TensionSystolique: f(80), TensionDiastolique: f(120)},
		{SpO2: f(110)},
	} {
		_, err := AjouterConstantes(db, p.ID, mauvais, "infirmier")
		saisie(t, err)
	}
	h, _ := HistoriqueConstantes(db, p.ID, 34)
	if len(h) != 2 || h[0].ID != c.ID {
		t.Fatalf("historique : %d", len(h))
	}
	// Chez un enfant, le pouls de 120 n'est pas coloré.
	enfant, _ := Creer(db, Identite{Nom: "Mwamba", Prenom: "Grâce", Sexe: "F", DateNaissance: time.Now().AddDate(-3, 0, 0).Format("2006-01-02")}, "accueil", false)
	ce, _ := AjouterConstantes(db, enfant.ID, Constantes{Pouls: f(120), Temperature: f(39)}, "infirmier")
	if ce.Anomalies["pouls"] != "" || ce.Anomalies["temperature"] != "haut" {
		t.Fatalf("anomalies enfant : %v", ce.Anomalies)
	}
}

func TestDocuments(t *testing.T) {
	db := base(t)
	p, _ := Creer(db, josephine(), "accueil", false)
	pdf := []byte("%PDF-1.4\n%contenu")
	id, err := AjouterDocument(db, p.ID, `C:\Users\scan\..\résultat "labo".pdf`, "Échographie", pdf, "accueil")
	if err != nil {
		t.Fatal(err)
	}
	d, contenu, err := ContenuDocument(db, p.ID, id)
	if err != nil || d.Type != "application/pdf" || string(contenu) != string(pdf) || strings.ContainsAny(d.NomFichier, `\/"`) {
		t.Fatalf("document : %+v %v", d, err)
	}
	_, err = AjouterDocument(db, p.ID, "virus.exe", "", []byte("MZ\x90\x00 programme"), "accueil")
	saisie(t, err)
	_, err = AjouterDocument(db, p.ID, "gros.pdf", "", append([]byte("%PDF-"), make([]byte, TailleMaxDocument)...), "accueil")
	saisie(t, err)
	// Un document n'est lisible que depuis le dossier de son patient.
	if _, _, err := ContenuDocument(db, p.ID+1, id); !errors.Is(err, ErrIntrouvable) {
		t.Fatalf("err = %v", err)
	}
}

func TestNumerosAvecMarqueDuSite(t *testing.T) {
	db := base(t)
	annee := time.Now().Year()
	ancien, err := Creer(db, josephine(), "accueil", false)
	if err != nil {
		t.Fatal(err)
	}
	if err := parametres.DefinirMarqueSite(db, " ts1 "); err != nil {
		t.Fatal(err)
	}
	p1, err := Creer(db, Identite{Nom: "Nzuzi", Prenom: "Patrick", Sexe: "M"}, "accueil", false)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := Creer(db, Identite{Nom: "Lukusa", Prenom: "Aimée", Sexe: "F"}, "accueil", false)
	if err != nil {
		t.Fatal(err)
	}
	if p1.Numero != fmt.Sprintf("TS1-%d-00001", annee) || p2.Numero != fmt.Sprintf("TS1-%d-00002", annee) {
		t.Fatalf("numéros avec marque : %s, %s", p1.Numero, p2.Numero)
	}
	// L'ancien dossier garde son numéro, et on le retrouve toujours.
	if p, err := Lire(db, ancien.ID); err != nil || p.Numero != fmt.Sprintf("KM-%d-00001", annee) {
		t.Fatalf("ancien dossier : %v %+v", err, p)
	}
	// Sans marque, la suite des anciens numéros reprend.
	if err := parametres.DefinirMarqueSite(db, ""); err != nil {
		t.Fatal(err)
	}
	p3, err := Creer(db, Identite{Nom: "Kabeya", Prenom: "Jean", Sexe: "M"}, "accueil", false)
	if err != nil || p3.Numero != fmt.Sprintf("KM-%d-00002", annee) {
		t.Fatalf("retour sans marque : %v %+v", err, p3)
	}
}
