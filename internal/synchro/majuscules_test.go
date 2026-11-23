package synchro_test

import (
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/clinique"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/synchro"
)

// Les anciennes fiches passent en majuscules, partent vers le serveur en
// ligne, et gardent leurs heures de modification (multi-sites).
func TestAnciennesFichesEnMajuscules(t *testing.T) {
	local, _ := clinique.NouveauRegistre(t.TempDir())
	local.Preparer = synchro.Preparer
	defer local.Fermer()
	c, err := local.Creer("essai", "Clinique d'essai")
	if err != nil {
		t.Fatal(err)
	}
	db := c.DB
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO patients (numero, nom, post_nom, prenom, sexe, email, ville, adresse, etat_civil, cree_le, cree_par, modifie_le)
		VALUES ('KM-2026-00001', 'Mbuyi', 'Kalenga', 'Joséphine', 'F', 'jo@exemple.cd', 'Kinshasa', 'av. de la Paix, n° 3', 'Marié(e)', '2026-10-01', 'accueil', '2026-10-01')`)
	exec(`INSERT INTO patients (numero, nom, sexe, cree_le, cree_par, modifie_le)
		VALUES ('KM-2026-00002', 'KABEYA', 'M', '2026-10-01', 'accueil', '2026-10-01')`)
	exec(`INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le) VALUES ('patients', 'KM-2026-00001', 'prenom', '2026-10-05T08:00:00.000Z')`)
	exec(`DELETE FROM synchro_journal`)

	n, err := patients.MettreEnMajuscules(db)
	if err != nil || n != 1 {
		t.Fatalf("conversion : %d %v", n, err)
	}
	var nom, postNom, prenom, email, ville, adresse, etat string
	if err := db.QueryRow(`SELECT nom, post_nom, prenom, email, ville, adresse, etat_civil FROM patients WHERE numero = 'KM-2026-00001'`).
		Scan(&nom, &postNom, &prenom, &email, &ville, &adresse, &etat); err != nil {
		t.Fatal(err)
	}
	if nom != "MBUYI" || postNom != "KALENGA" || prenom != "JOSÉPHINE" || ville != "KINSHASA" || adresse != "AV. DE LA PAIX, N° 3" ||
		email != "jo@exemple.cd" || etat != "Marié(e)" {
		t.Fatalf("fiche : %s %s %s %s %s %s %s", nom, postNom, prenom, email, ville, adresse, etat)
	}
	// Heures de modification inchangées : pas de nouvelle ligne, l'ancienne gardée.
	var lignes int
	var quand string
	db.QueryRow(`SELECT count(*), max(modifie_le) FROM champs_modifies`).Scan(&lignes, &quand)
	if lignes != 1 || quand != "2026-10-05T08:00:00.000Z" {
		t.Fatalf("heures : %d %s", lignes, quand)
	}
	var fusion int
	db.QueryRow(`SELECT count(*) FROM fusion_en_cours`).Scan(&fusion)
	if fusion != 0 {
		t.Fatal("fusion_en_cours pas vidée")
	}
	// La fiche part vers le serveur en ligne.
	var aEnvoyer int
	db.QueryRow(`SELECT count(*) FROM synchro_journal WHERE tableau = 'patients'`).Scan(&aEnvoyer)
	if aEnvoyer == 0 {
		t.Fatal("la fiche convertie n'est pas notée pour la synchro")
	}
	// Une seule fois : ensuite il n'y a plus rien à faire.
	if n, err := patients.MettreEnMajuscules(db); err != nil || n != 0 {
		t.Fatalf("deuxième passage : %d %v", n, err)
	}
}
