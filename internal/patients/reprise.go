package patients

import (
	"database/sql"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
)

// Reprise enregistre les patients venus d'un autre logiciel (par exemple
// MedicoSoft), dans une transaction ouverte par l'appelant. Un patient
// déjà connu (même ancien numéro, ou même nom et même date de naissance,
// ou même nom et même téléphone) n'est pas recréé : Ajouter renvoie le
// dossier existant, pour y rattacher son historique.
type Reprise struct {
	tx      *sql.Tx
	vus     index
	prefixe string
	rang    int
	auteur  string
	quand   time.Time
}

// NouvelleReprise prépare la reprise : elle lit une seule fois les
// patients déjà enregistrés.
func NouvelleReprise(tx *sql.Tx, auteur string, quand time.Time) (*Reprise, error) {
	vus, err := indexDoublons(tx)
	if err != nil {
		return nil, err
	}
	prefixe, rang, err := prochainRang(tx, quand.Year())
	if err != nil {
		return nil, err
	}
	return &Reprise{tx: tx, vus: vus, prefixe: prefixe, rang: rang, auteur: auteur, quand: quand}, nil
}

// Ajouter enregistre le patient s'il est nouveau. nouveau est faux quand
// le patient existait déjà (raison dit pourquoi). Les champs trop longs
// sont coupés et les téléphones ou dates impossibles laissés vides :
// l'ancien logiciel n'appliquait pas les mêmes règles.
func (r *Reprise) Ajouter(ancien string, i Identite, creeLe string) (id int64, numero string, nouveau bool, raison string, err error) {
	assouplir(&i, r.quand)
	if err := i.nettoyer(r.quand); err != nil {
		return 0, "", false, "", err
	}
	if utf8.RuneCountInString(ancien) > 40 {
		ancien = string([]rune(ancien)[:40])
	}
	cles := clesDoublon(ancien, i)
	if d, raison, ok := r.vus.trouver(cles); ok {
		return d.id, d.numero, false, raison, nil
	}
	numero = fmt.Sprintf("%s%05d", r.prefixe, r.rang)
	if creeLe == "" {
		creeLe = horodatage(r.quand)
	}
	m := horodatage(r.quand)
	res, err := r.tx.Exec(`INSERT INTO patients (numero, ancien_numero, nom, post_nom, prenom, sexe, date_naissance,
		lieu_naissance, nationalite, telephone1, telephone2, telephone3, email, profession, etat_civil, ville, commune,
		adresse, contact_nom, contact_telephone, numero_fosa, recherche, cree_le, cree_par, modifie_le)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		numero, ancien, i.Nom, i.PostNom, i.Prenom, i.Sexe, i.DateNaissance, i.LieuNaissance,
		i.Nationalite, i.Telephone1, i.Telephone2, i.Telephone3, i.Email, i.Profession, i.EtatCivil, i.Ville,
		i.Commune, i.Adresse, i.ContactNom, i.ContactTelephone, i.NumeroFOSA, texteRecherche(numero, ancien, i), creeLe, r.auteur, m)
	if err != nil {
		return 0, "", false, "", err
	}
	id, _ = res.LastInsertId()
	if _, err := r.tx.Exec(`INSERT INTO prises_en_charge (patient_id, organisme_id, matricule, depuis, enregistre_par)
		VALUES (?, NULL, '', ?, ?)`, id, m, r.auteur); err != nil {
		return 0, "", false, "", err
	}
	r.rang++
	r.vus.ajouter(cles, dejaVu{numero: numero, id: id})
	return id, numero, true, "", nil
}

// assouplir corrige ce qui ferait refuser un patient d'un autre logiciel.
func assouplir(i *Identite, aujourdhui time.Time) {
	i.Nom = strings.ToUpper(strings.TrimSpace(i.Nom))
	if i.Nom == "" {
		i.Nom = "SANS NOM"
	}
	if s := sexes[parametres.Cle(strings.Trim(i.Sexe, ". "))]; s != "" {
		i.Sexe = s
	}
	if e, ok := etatsCivils[parametres.Cle(strings.Trim(i.EtatCivil, ". "))]; ok {
		i.EtatCivil = e
	}
	if i.DateNaissance != "" {
		n, err := time.Parse("2006-01-02", i.DateNaissance)
		if err != nil || n.After(aujourdhui) || aujourdhui.Year()-n.Year() > 130 {
			i.DateNaissance = ""
		}
	}
	tels := []string{}
	for _, t := range []string{i.Telephone1, i.Telephone2, i.Telephone3} {
		for _, t := range separeTelephones.Split(t, -1) {
			if t = strings.Join(strings.Fields(t), " "); telephoneValide.MatchString(t) && len(tels) < 3 {
				tels = append(tels, t)
			}
		}
	}
	tels = append(tels, "", "", "")
	i.Telephone1, i.Telephone2, i.Telephone3 = tels[0], tels[1], tels[2]
	if t := strings.Join(strings.Fields(i.ContactTelephone), " "); !telephoneValide.MatchString(t) {
		i.ContactTelephone = ""
	}
	i.Email = strings.TrimSpace(i.Email)
	if _, err := mail.ParseAddress(i.Email); err != nil || strings.ContainsAny(i.Email, " <>") {
		i.Email = ""
	}
	for _, c := range []struct {
		v   *string
		max int
	}{{&i.Nom, 60}, {&i.PostNom, 60}, {&i.Prenom, 60}, {&i.LieuNaissance, 80}, {&i.Nationalite, 60},
		{&i.Profession, 80}, {&i.EtatCivil, 30}, {&i.Ville, 60}, {&i.Commune, 60}, {&i.Adresse, 200},
		{&i.ContactNom, 100}, {&i.NumeroFOSA, 40}, {&i.Email, 120}} {
		v := strings.Join(strings.Fields(*c.v), " ")
		if utf8.RuneCountInString(v) > c.max {
			v = string([]rune(v)[:c.max])
		}
		*c.v = v
	}
}
