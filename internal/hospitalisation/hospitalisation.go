// Package hospitalisation gère la carte des lits et les séjours : le
// médecin admet un patient dans un lit, le transfère, puis prononce sa
// sortie ; le lit passe alors « en nettoyage » jusqu'à ce qu'un soignant
// le remette « libre ».
package hospitalisation

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// ErrIntrouvable signale un lit ou un séjour inconnu.
var ErrIntrouvable = errors.New("introuvable")

// maintenant est remplacée dans les tests.
var maintenant = time.Now

func horodatage() string { return maintenant().UTC().Format(time.RFC3339) }

// ModesSortie sont les façons dont un séjour se termine, dans l'ordre
// proposé au médecin.
var ModesSortie = []string{"gueri", "ameliore", "transfere", "contre_avis", "evade", "decede"}

// LibellesSortie donne le libellé de chaque mode de sortie.
var LibellesSortie = map[string]string{
	"gueri":       "Guéri",
	"ameliore":    "Amélioré",
	"transfere":   "Transféré vers un autre établissement",
	"contre_avis": "Sorti contre avis médical",
	"evade":       "Parti sans autorisation",
	"decede":      "Décédé",
}

// Patient résume le patient hospitalisé.
type Patient struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	NomComplet string `json:"nomComplet"`
	Sexe       string `json:"sexe"`
	Age        int    `json:"age"` // -1 si inconnu
}

// Sejour est l'hospitalisation d'un patient.
type Sejour struct {
	ID         int64   `json:"id"`
	Numero     string  `json:"numero"`
	Patient    Patient `json:"patient"`
	LitID      int64   `json:"litId"`
	Lit        string  `json:"lit"`
	Chambre    string  `json:"chambre"`
	ServiceID  int64   `json:"serviceId"`
	Service    string  `json:"service"`
	MedecinID  int64   `json:"medecinId"`
	Medecin    string  `json:"medecin"`
	Motif      string  `json:"motif"`
	Statut     string  `json:"statut"` // en_cours, sorti
	AdmisLe    string  `json:"admisLe"`
	AdmisPar   string  `json:"admisPar"`
	SortiLe    *string `json:"sortiLe"`
	SortiPar   string  `json:"sortiPar"`
	ModeSortie string  `json:"modeSortie"`
	NoteSortie string  `json:"noteSortie"`
	// Jours compte les journées d'hospitalisation : le jour d'entrée
	// compte pour une, puis chaque nuit passée en ajoute une.
	Jours int `json:"jours"`
}

// Lit est une case de la carte des lits.
type Lit struct {
	ID        int64   `json:"id"`
	Nom       string  `json:"nom"`
	Chambre   string  `json:"chambre"`
	ServiceID int64   `json:"serviceId"`
	Service   string  `json:"service"`
	Statut    string  `json:"statut"` // libre, occupe, nettoyage, reserve
	Note      string  `json:"note"`   // pour qui le lit est réservé
	StatutLe  string  `json:"statutLe"`
	Sejour    *Sejour `json:"sejour"`
}

// Carte renvoie les lits actifs, par service puis chambre, avec le séjour
// en cours de chaque lit occupé.
func Carte(db *sql.DB) ([]Lit, error) {
	rows, err := db.Query(`SELECT l.id, l.nom, l.chambre, l.service_id, s.nom, l.statut, l.note, l.statut_le
		FROM lits l JOIN services s ON s.id = l.service_id WHERE l.actif = 1
		ORDER BY s.nom COLLATE NOCASE, l.chambre COLLATE NOCASE, length(l.nom), l.nom COLLATE NOCASE`)
	if err != nil {
		return nil, err
	}
	lits := []Lit{}
	for rows.Next() {
		var l Lit
		if err := rows.Scan(&l.ID, &l.Nom, &l.Chambre, &l.ServiceID, &l.Service, &l.Statut, &l.Note, &l.StatutLe); err != nil {
			rows.Close()
			return nil, err
		}
		lits = append(lits, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	enCours, err := listerSejours(db, `WHERE x.statut = 'en_cours'`)
	if err != nil {
		return nil, err
	}
	parLit := map[int64]*Sejour{}
	for i := range enCours {
		parLit[enCours[i].LitID] = &enCours[i]
	}
	for i := range lits {
		lits[i].Sejour = parLit[lits[i].ID]
	}
	return lits, nil
}

// Admission est ce que le médecin saisit pour hospitaliser un patient.
type Admission struct {
	PatientID int64  `json:"patientId"`
	LitID     int64  `json:"litId"`
	MedecinID int64  `json:"medecinId"` // médecin responsable du séjour
	Motif     string `json:"motif"`
}

// Admettre hospitalise le patient dans un lit libre (ou réservé pour lui).
func Admettre(db *sql.DB, a Admission, auteur string) (*Sejour, error) {
	if err := patientActif(db, a.PatientID); err != nil {
		return nil, err
	}
	if err := medecinActif(db, a.MedecinID); err != nil {
		return nil, err
	}
	m, err := texte("Le motif d'hospitalisation", a.Motif, 1, 300)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var deja string
	err = tx.QueryRow(`SELECT l.nom FROM sejours s JOIN lits l ON l.id = s.lit_id
		WHERE s.patient_id = ? AND s.statut = 'en_cours'`, a.PatientID).Scan(&deja)
	if err == nil {
		return nil, ErreurSaisie("Ce patient est déjà hospitalisé (lit " + deja + ").")
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	service, prix, err := prendreLit(tx, a.LitID)
	if err != nil {
		return nil, err
	}
	numero, err := nouveauNumero(tx)
	if err != nil {
		return nil, err
	}
	now := horodatage()
	res, err := tx.Exec(`INSERT INTO sejours (numero, patient_id, lit_id, service_id, medecin_id, motif, admis_le, admis_par)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, numero, a.PatientID, a.LitID, service, a.MedecinID, m, now, auteur)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO mouvements_lits (sejour_id, lit_id, service_id, debut, par, prix_jour) VALUES (?, ?, ?, ?, ?, ?)`,
		id, a.LitID, service, now, auteur, prix); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireSejour(db, id)
}

// Transferer installe le patient dans un autre lit, du même service ou
// d'un autre. L'ancien lit passe « en nettoyage ».
func Transferer(db *sql.DB, sejourID, litID int64, motif, auteur string) (*Sejour, error) {
	m, err := texte("Le motif du transfert", motif, 0, 200)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	ancien, err := sejourEnCours(tx, sejourID)
	if err != nil {
		return nil, err
	}
	if ancien == litID {
		return nil, ErreurSaisie("Le patient est déjà dans ce lit.")
	}
	service, prix, err := prendreLit(tx, litID)
	if err != nil {
		return nil, err
	}
	now := horodatage()
	if err := libererLit(tx, ancien, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE mouvements_lits SET fin = ? WHERE sejour_id = ? AND fin IS NULL`, now, sejourID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`INSERT INTO mouvements_lits (sejour_id, lit_id, service_id, debut, motif, par, prix_jour)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, sejourID, litID, service, now, m, auteur, prix); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE sejours SET lit_id = ?, service_id = ? WHERE id = ?`, litID, service, sejourID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireSejour(db, sejourID)
}

// Sortie termine le séjour avec son mode ; le lit passe « en nettoyage ».
func Sortie(db *sql.DB, sejourID int64, mode, note, auteur string) (*Sejour, error) {
	if _, ok := LibellesSortie[mode]; !ok {
		return nil, ErreurSaisie("Choisissez le mode de sortie.")
	}
	n, err := texte("La note de sortie", note, 0, 500)
	if err != nil {
		return nil, err
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	lit, err := sejourEnCours(tx, sejourID)
	if err != nil {
		return nil, err
	}
	now := horodatage()
	if err := libererLit(tx, lit, now); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE mouvements_lits SET fin = ? WHERE sejour_id = ? AND fin IS NULL`, now, sejourID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(`UPDATE sejours SET statut = 'sorti', sorti_le = ?, sorti_par = ?, mode_sortie = ?, note_sortie = ?
		WHERE id = ?`, now, auteur, mode, n, sejourID); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LireSejour(db, sejourID)
}

// ChangerStatutLit remet « libre » un lit nettoyé, réserve un lit libre
// (note : pour qui) ou annule une réservation. Les lits occupés changent
// seulement par une admission, un transfert ou une sortie.
func ChangerStatutLit(db *sql.DB, litID int64, statut, note string) (*Lit, error) {
	n, err := texte("La note de réservation", note, 0, 120)
	if err != nil {
		return nil, err
	}
	var actuel string
	var actif bool
	err = db.QueryRow(`SELECT statut, actif FROM lits WHERE id = ?`, litID).Scan(&actuel, &actif)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !actif) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	switch {
	case statut == "libre" && (actuel == "nettoyage" || actuel == "reserve"):
		n = ""
	case statut == "reserve" && actuel == "libre":
		if n == "" {
			return nil, ErreurSaisie("Indiquez pour qui le lit est réservé.")
		}
	case statut == "nettoyage" && actuel == "libre":
		n = ""
	default:
		return nil, ErreurSaisie("Ce changement n'est pas possible pour ce lit.")
	}
	res, err := db.Exec(`UPDATE lits SET statut = ?, note = ?, statut_le = ? WHERE id = ? AND statut = ?`,
		statut, n, horodatage(), litID, actuel)
	if err != nil {
		return nil, err
	}
	if k, _ := res.RowsAffected(); k == 0 {
		return nil, ErreurSaisie("Ce lit vient de changer d'état. Rechargez la carte.")
	}
	return lireLit(db, litID)
}

// SejoursTermines renvoie les séjours terminés, du plus récent au plus
// ancien (limite : les n derniers).
func SejoursTermines(db *sql.DB, n int) ([]Sejour, error) {
	return listerSejours(db, `WHERE x.statut = 'sorti' ORDER BY x.sorti_le DESC LIMIT ?`, n)
}

// SejoursDuPatient renvoie les séjours d'un patient, le plus récent d'abord.
func SejoursDuPatient(db *sql.DB, patientID int64) ([]Sejour, error) {
	return listerSejours(db, `WHERE x.patient_id = ? ORDER BY x.admis_le DESC`, patientID)
}

// Mouvement est une étape du parcours du patient pendant son séjour.
type Mouvement struct {
	Lit     string  `json:"lit"`
	Chambre string  `json:"chambre"`
	Service string  `json:"service"`
	Debut   string  `json:"debut"`
	Fin     *string `json:"fin"`
	Motif   string  `json:"motif"`
	Par     string  `json:"par"`
}

// Parcours renvoie les lits occupés pendant un séjour, dans l'ordre.
func Parcours(db *sql.DB, sejourID int64) ([]Mouvement, error) {
	rows, err := db.Query(`SELECT l.nom, l.chambre, s.nom, m.debut, m.fin, m.motif, m.par FROM mouvements_lits m
		JOIN lits l ON l.id = m.lit_id JOIN services s ON s.id = m.service_id
		WHERE m.sejour_id = ? ORDER BY m.debut, m.id`, sejourID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Mouvement{}
	for rows.Next() {
		var m Mouvement
		if err := rows.Scan(&m.Lit, &m.Chambre, &m.Service, &m.Debut, &m.Fin, &m.Motif, &m.Par); err != nil {
			return nil, err
		}
		res = append(res, m)
	}
	return res, rows.Err()
}

// LireSejour renvoie un séjour.
func LireSejour(db *sql.DB, id int64) (*Sejour, error) {
	l, err := listerSejours(db, `WHERE x.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrIntrouvable
	}
	return &l[0], nil
}

// Personne est un médecin proposé dans les listes.
type Personne struct {
	ID         int64  `json:"id"`
	NomComplet string `json:"nomComplet"`
}

// Medecins renvoie les médecins actifs de la clinique.
func Medecins(db *sql.DB) ([]Personne, error) {
	rows, err := db.Query(`SELECT id, nom_complet FROM utilisateurs WHERE role = ? AND actif = 1
		ORDER BY nom_complet COLLATE NOCASE`, string(roles.Medecin))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Personne{}
	for rows.Next() {
		var p Personne
		if err := rows.Scan(&p.ID, &p.NomComplet); err != nil {
			return nil, err
		}
		res = append(res, p)
	}
	return res, rows.Err()
}

// ---------- Outils ----------

func lireLit(db *sql.DB, id int64) (*Lit, error) {
	var l Lit
	err := db.QueryRow(`SELECT l.id, l.nom, l.chambre, l.service_id, s.nom, l.statut, l.note, l.statut_le
		FROM lits l JOIN services s ON s.id = l.service_id WHERE l.id = ?`, id).
		Scan(&l.ID, &l.Nom, &l.Chambre, &l.ServiceID, &l.Service, &l.Statut, &l.Note, &l.StatutLe)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	return &l, err
}

// prendreLit occupe un lit libre ou réservé et renvoie son service et
// son prix par jour.
func prendreLit(tx *sql.Tx, litID int64) (service, prix int64, err error) {
	var statut, nom string
	var actif bool
	err = tx.QueryRow(`SELECT service_id, prix_jour, statut, nom, actif FROM lits WHERE id = ?`, litID).
		Scan(&service, &prix, &statut, &nom, &actif)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !actif) {
		return 0, 0, ErreurSaisie("Choisissez un lit dans la carte.")
	}
	if err != nil {
		return 0, 0, err
	}
	switch statut {
	case "occupe":
		return 0, 0, ErreurSaisie("Le lit " + nom + " est déjà occupé.")
	case "nettoyage":
		return 0, 0, ErreurSaisie("Le lit " + nom + " est en nettoyage : remettez-le « libre » une fois prêt.")
	}
	_, err = tx.Exec(`UPDATE lits SET statut = 'occupe', note = '', statut_le = ? WHERE id = ?`, horodatage(), litID)
	return service, prix, err
}

func libererLit(tx *sql.Tx, litID int64, now string) error {
	_, err := tx.Exec(`UPDATE lits SET statut = 'nettoyage', note = '', statut_le = ? WHERE id = ?`, now, litID)
	return err
}

// sejourEnCours renvoie le lit d'un séjour qui n'est pas terminé.
func sejourEnCours(tx *sql.Tx, id int64) (int64, error) {
	var lit int64
	var statut string
	err := tx.QueryRow(`SELECT lit_id, statut FROM sejours WHERE id = ?`, id).Scan(&lit, &statut)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrIntrouvable
	}
	if err != nil {
		return 0, err
	}
	if statut != "en_cours" {
		return 0, ErreurSaisie("Ce séjour est terminé.")
	}
	return lit, nil
}

// nouveauNumero donne le numéro de séjour suivant de l'année : H26-0001,
// précédé de la marque du site s'il en a une (TS1-H26-0001).
func nouveauNumero(tx *sql.Tx) (string, error) {
	marque, err := parametres.MarqueSite(tx)
	if err != nil {
		return "", err
	}
	prefixe := parametres.AvecMarque(marque, "H"+maintenant().Format("06")+"-")
	var n sql.NullInt64
	err = tx.QueryRow(`SELECT max(CAST(substr(numero, ?) AS INTEGER)) FROM sejours WHERE substr(numero, 1, ?) = ?`,
		len(prefixe)+1, len(prefixe), prefixe).Scan(&n)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%04d", prefixe, n.Int64+1), nil
}

func patientActif(db *sql.DB, id int64) error {
	var ok bool
	err := db.QueryRow(`SELECT actif FROM patients WHERE id = ?`, id).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return ErreurSaisie("Choisissez un patient dans la liste.")
	}
	if err == nil && !ok {
		return ErreurSaisie("Le dossier de ce patient est désactivé. Réactivez-le d'abord.")
	}
	return err
}

func medecinActif(db *sql.DB, id int64) error {
	var role string
	var actif bool
	err := db.QueryRow(`SELECT role, actif FROM utilisateurs WHERE id = ?`, id).Scan(&role, &actif)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!actif || roles.Role(role) != roles.Medecin)) {
		return ErreurSaisie("Choisissez le médecin responsable dans la liste.")
	}
	return err
}

func texte(champ, v string, min, max int) (string, error) {
	v = strings.Join(strings.Fields(v), " ")
	n := utf8.RuneCountInString(v)
	if n < min {
		return "", ErreurSaisie(champ + " est obligatoire.")
	}
	if n > max {
		return "", ErreurSaisie(fmt.Sprintf("%s est trop long (%d caractères au maximum).", champ, max))
	}
	return v, nil
}

func listerSejours(db *sql.DB, fin string, args ...any) ([]Sejour, error) {
	rows, err := db.Query(`SELECT x.id, x.numero, x.patient_id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe,
		p.date_naissance, x.lit_id, l.nom, l.chambre, x.service_id, s.nom, x.medecin_id, u.nom_complet, x.motif,
		x.statut, x.admis_le, x.admis_par, x.sorti_le, x.sorti_par, x.mode_sortie, x.note_sortie
		FROM sejours x JOIN patients p ON p.id = x.patient_id JOIN lits l ON l.id = x.lit_id
		JOIN services s ON s.id = x.service_id JOIN utilisateurs u ON u.id = x.medecin_id `+fin, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Sejour{}
	for rows.Next() {
		var x Sejour
		var nom, postNom, prenom, naissance string
		if err := rows.Scan(&x.ID, &x.Numero, &x.Patient.ID, &x.Patient.Numero, &nom, &postNom, &prenom, &x.Patient.Sexe,
			&naissance, &x.LitID, &x.Lit, &x.Chambre, &x.ServiceID, &x.Service, &x.MedecinID, &x.Medecin, &x.Motif,
			&x.Statut, &x.AdmisLe, &x.AdmisPar, &x.SortiLe, &x.SortiPar, &x.ModeSortie, &x.NoteSortie); err != nil {
			return nil, err
		}
		i := patients.Identite{Nom: nom, PostNom: postNom, Prenom: prenom, DateNaissance: naissance}
		x.Patient.NomComplet = i.NomComplet()
		x.Patient.Age = i.Age(maintenant())
		x.Jours = jours(x.AdmisLe, x.SortiLe)
		res = append(res, x)
	}
	return res, rows.Err()
}

// jours compte les journées d'hospitalisation, en dates locales : entré
// et sorti le même jour = 1 ; entré lundi, sorti mercredi = 3.
func jours(admis string, sorti *string) int {
	debut, err := time.Parse(time.RFC3339, admis)
	if err != nil {
		return 0
	}
	fin := maintenant()
	if sorti != nil {
		if f, err := time.Parse(time.RFC3339, *sorti); err == nil {
			fin = f
		}
	}
	d := debut.In(time.Local)
	f := fin.In(time.Local)
	j0 := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.Local)
	j1 := time.Date(f.Year(), f.Month(), f.Day(), 0, 0, 0, 0, time.Local)
	n := int(j1.Sub(j0).Hours()/24+0.5) + 1
	if n < 1 {
		n = 1
	}
	return n
}
