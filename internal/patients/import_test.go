package patients

import (
	"database/sql"
	"strconv"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/tableur"
)

func TestImporter(t *testing.T) {
	db := base(t)
	if _, err := parametres.EnregistrerOrganisme(db, parametres.Organisme{Nom: "Brasserie du Fleuve", Type: "entreprise", TauxPriseEnCharge: 80, Actif: true}); err != nil {
		t.Fatal(err)
	}
	deja, err := Creer(db, josephine(), "accueil", false)
	if err != nil {
		t.Fatal(err)
	}
	// Un registre « à la main » : titres en majuscules, une ligne de titre
	// au-dessus, une colonne inconnue, des formats variés.
	fichier := tableur.Ecrire("Registre", [][]string{
		{"REGISTRE DES PATIENTS 2025"},
		{"N° DOSSIER", "NOMS", "SEXE", "DATE DE NAISSANCE", "TÉLÉPHONE", "ENTREPRISE", "MATRICULE", "RELIGION"},
		{"PS-1", "KABEYA Paul", "Masculin", "02/11/1978", "0820000003 / 0990000004", "brasserie du fleuve", "BF-2201", "x"},
		{"PS-2", "MBUYI KALENGA Joséphine", "F", "14/03/1992", "", "", "", ""}, // déjà enregistrée
		{"PS-3", "TSHIMANGA Marie", "", "1990", "", "", "", ""},                // sexe vide
		{"PS-4", "LUKUSA NGOYI Anne-Marie", "femme", "1985", "abc", "Mutuelle X", "M-1", ""},
		{"PS-1", "KABEYA Pierre", "M", "", "", "", "", ""}, // même ancien numéro que la 3e ligne
		{"", "", "", "", "", "", "", ""},
		{"PS-6", "ILUNGA Jean", "H", "32947", "", "Privé", "", ""},
	})
	r, err := Importer(db, fichier, "directeur", true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Lignes != 6 || r.Importes != 3 || r.Erreurs != 1 || r.Doublons != 2 || len(r.Ignorees) != 1 {
		t.Fatalf("essai : %+v", r)
	}
	if n := compter(t, db); n != 1 {
		t.Fatalf("l'essai a enregistré %d patients", n)
	}
	messages := ""
	for _, m := range r.Remarques {
		messages += m.Genre + " " + itoa(m.Ligne) + " " + m.Message + "\n"
	}
	for _, attendu := range []string{"doublon 4 Déjà enregistré sous le numéro " + deja.Numero, "erreur 5 Le sexe est vide",
		"avertissement 6 Date de naissance « 1985 »", "avertissement 6 Téléphone « abc »", "avertissement 6 Organisme « Mutuelle X » inconnu",
		"doublon 7 Même patient qu'à la ligne 3 (même ancien numéro)"} {
		if !strings.Contains(messages, attendu) {
			t.Errorf("manque %q dans\n%s", attendu, messages)
		}
	}

	r, err = Importer(db, fichier, "directeur", false)
	if err != nil || r.Importes != 3 {
		t.Fatalf("import : %+v %v", r, err)
	}
	l, _ := Chercher(db, "PS-1", false)
	if len(l) != 1 || l[0].NomComplet != "KABEYA Paul" || l[0].Organisme != "Brasserie du Fleuve" {
		t.Fatalf("recherche par ancien numéro : %+v %+v", l, r)
	}
	p, _ := Lire(db, l[0].ID)
	if p.Sexe != "M" || p.DateNaissance != "1978-11-02" || p.Telephone2 != "0990000004" || p.AncienNumero != "PS-1" {
		t.Fatalf("patient importé : %+v", p)
	}
	l, _ = Chercher(db, "ilunga", false)
	if p, _ := Lire(db, l[0].ID); p.DateNaissance != "1990-03-15" || l[0].Organisme != "" {
		t.Fatalf("Ilunga : %+v %+v", p, l)
	}
	// Réimporter le même fichier n'ajoute personne.
	r, _ = Importer(db, fichier, "directeur", false)
	if r.Importes != 0 || r.Doublons != 5 {
		t.Fatalf("réimport : %+v", r)
	}
	// Le numéro continue après l'import.
	if p, _ := Creer(db, Identite{Nom: "Nouveau", Sexe: "F"}, "accueil", false); !strings.HasSuffix(p.Numero, "00005") {
		t.Fatalf("numéro après import : %s", p.Numero)
	}
	if _, err := Importer(db, tableur.Ecrire("x", [][]string{{"Nom", "Ville"}, {"A", "B"}}), "d", true); err == nil || !strings.Contains(err.Error(), "Sexe") {
		t.Fatalf("sans colonne sexe : %v", err)
	}
}

func compter(t *testing.T, db *sql.DB) int {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM patients`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func itoa(n int) string { return strconv.Itoa(n) }

func TestExemplesDuModele(t *testing.T) {
	for _, e := range ExemplesImport {
		if len(e) != len(ChampsImport)-1 {
			t.Fatalf("exemple de %d colonnes pour %d titres", len(e), len(ChampsImport)-1)
		}
	}
}
