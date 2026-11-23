package patients

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/christiankass/kassmedical-plus/internal/audit"
)

// colonnesMajuscules sont les informations de l'identité écrites en
// MAJUSCULES (les mêmes que dans nettoyer).
var colonnesMajuscules = []string{"nom", "post_nom", "prenom", "lieu_naissance", "nationalite",
	"profession", "ville", "commune", "adresse", "contact_nom", "numero_fosa"}

// MettreEnMajuscules met en MAJUSCULES les fiches enregistrées avant
// cette règle (demande de christian, 23/11/2026). Elle est appelée à
// chaque ouverture de la base sur le serveur de la clinique et ne touche
// que les fiches qui ont encore des minuscules : après le premier passage,
// elle ne fait plus rien. Renvoie le nombre de fiches changées.
//
// Les changements partent vers le serveur en ligne comme toute
// modification (synchro_journal). Pour le multi-sites, l'heure de
// modification de chaque information (champs_modifies) est gardée telle
// quelle : changer la casse n'est pas une vraie modification, et elle ne
// doit pas l'emporter sur une modification faite dans un autre site.
//
// Le serveur en ligne ne l'appelle pas : il ne modifie jamais les copies
// des cliniques, il reçoit les fiches converties par la synchro.
func MettreEnMajuscules(db *sql.DB) (int, error) {
	// Premier tri en SQL : une lettre minuscule (latine, accentuée ou
	// non). Go décide ensuite pour de bon avec strings.ToUpper.
	var conditions []string
	for _, c := range colonnesMajuscules {
		conditions = append(conditions, fmt.Sprintf("%s GLOB '*[a-zß-ÿœ]*'", c))
	}
	rows, err := db.Query(`SELECT id, ` + strings.Join(colonnesMajuscules, ", ") +
		` FROM patients WHERE ` + strings.Join(conditions, " OR "))
	if err != nil {
		return 0, err
	}
	type fiche struct {
		id      int64
		valeurs []string
	}
	var aChanger []fiche
	for rows.Next() {
		f := fiche{valeurs: make([]string, len(colonnesMajuscules))}
		cibles := []any{&f.id}
		for i := range f.valeurs {
			cibles = append(cibles, &f.valeurs[i])
		}
		if err := rows.Scan(cibles...); err != nil {
			rows.Close()
			return 0, err
		}
		change := false
		for i, v := range f.valeurs {
			if h := strings.ToUpper(v); h != v {
				f.valeurs[i], change = h, true
			}
		}
		if change {
			aChanger = append(aChanger, f)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(aChanger) == 0 {
		return 0, nil
	}

	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	// Garder les heures de modification : les déclencheurs de
	// champs_modifies notent l'heure lue dans fusion_en_cours ; on leur
	// donne « 0 », puis on remet les heures d'avant.
	if _, err := tx.Exec(`CREATE TEMP TABLE heures_avant AS
		SELECT tableau, numero, colonne, modifie_le FROM champs_modifies WHERE tableau = 'patients'`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`DELETE FROM fusion_en_cours`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`INSERT INTO fusion_en_cours (horodatage) VALUES ('0')`); err != nil {
		return 0, err
	}
	affectations := make([]string, len(colonnesMajuscules))
	for i, c := range colonnesMajuscules {
		affectations[i] = c + " = ?"
	}
	maj, err := tx.Prepare(`UPDATE patients SET ` + strings.Join(affectations, ", ") + ` WHERE id = ?`)
	if err != nil {
		return 0, err
	}
	defer maj.Close()
	for _, f := range aChanger {
		args := make([]any, 0, len(f.valeurs)+1)
		for _, v := range f.valeurs {
			args = append(args, v)
		}
		if _, err := maj.Exec(append(args, f.id)...); err != nil {
			return 0, err
		}
	}
	for _, q := range []string{
		`DELETE FROM fusion_en_cours`,
		`DELETE FROM champs_modifies WHERE tableau = 'patients' AND modifie_le = '0'`,
		`INSERT INTO champs_modifies (tableau, numero, colonne, modifie_le)
			SELECT tableau, numero, colonne, modifie_le FROM temp.heures_avant WHERE true
			ON CONFLICT (tableau, numero, colonne) DO UPDATE SET modifie_le = excluded.modifie_le`,
		`DROP TABLE temp.heures_avant`,
	} {
		if _, err := tx.Exec(q); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	audit.Enregistrer(db, audit.Entree{Identifiant: "kassMedical+", Action: audit.MajusculesPatients,
		Details: fmt.Sprintf("%d fiche(s) patient mise(s) en majuscules", len(aChanger))})
	return len(aChanger), nil
}
