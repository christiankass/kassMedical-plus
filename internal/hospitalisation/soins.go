package hospitalisation

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/patients"
)

// Le suivi d'un séjour : le traitement prescrit par le médecin et les
// prises notées par les soignants (plan de prise), le dossier de soins
// (observations, soins réalisés, constantes) et les frais du séjour pour
// la caisse. Les comptes rendus opératoires sont dans operatoire.go.

// Voies d'administration proposées (le médecin peut en écrire une autre).
var Voies = []string{"Orale", "Intraveineuse (IV)", "Perfusion", "Intramusculaire (IM)", "Sous-cutanée (SC)",
	"Rectale", "Cutanée", "Inhalée", "Oculaire", "Vaginale"}

// StatutsPrise sont les façons de noter une prise.
var StatutsPrise = map[string]string{"administre": "Administré", "refuse": "Refusé", "reporte": "Reporté"}

// jourLocal renvoie la date locale d'un instant : AAAA-MM-JJ.
func jourLocal(t time.Time) string { return t.In(time.Local).Format(time.DateOnly) }

// Aujourdhui renvoie la date locale du jour.
func Aujourdhui() string { return jourLocal(maintenant()) }

// enCours vérifie qu'un séjour existe et n'est pas terminé ; il renvoie
// le patient et la date d'admission.
func enCours(q interface {
	QueryRow(string, ...any) *sql.Row
}, sejourID int64) (patient int64, admis string, err error) {
	var statut string
	err = q.QueryRow(`SELECT patient_id, admis_le, statut FROM sejours WHERE id = ?`, sejourID).Scan(&patient, &admis, &statut)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrIntrouvable
	}
	if err == nil && statut != "en_cours" {
		err = ErreurSaisie("Ce séjour est terminé : son dossier ne se modifie plus.")
	}
	return patient, admis, err
}

// ---------- Traitement ----------

// NouvellePrescription est une ligne du traitement saisie par le médecin.
type NouvellePrescription struct {
	ProduitID  *int64 `json:"produitId"` // produit de la pharmacie, si choisi
	Medicament string `json:"medicament"`
	Dose       string `json:"dose"`
	Voie       string `json:"voie"`
	Horaires   string `json:"horaires"` // « 8h, 14h, 20h »
	Debut      string `json:"debut"`    // AAAA-MM-JJ, vide = aujourd'hui
	Jours      int    `json:"jours"`    // durée en jours, 0 = jusqu'à l'arrêt
	Consignes  string `json:"consignes"`
}

// Prescription est une ligne du traitement.
type Prescription struct {
	ID          int64    `json:"id"`
	SejourID    int64    `json:"sejourId"`
	Medicament  string   `json:"medicament"`
	Dose        string   `json:"dose"`
	Voie        string   `json:"voie"`
	Horaires    []string `json:"horaires"`
	Debut       string   `json:"debut"`
	Fin         *string  `json:"fin"`
	Consignes   string   `json:"consignes"`
	PrescritLe  string   `json:"prescritLe"`
	PrescritPar string   `json:"prescritPar"`
	ArreteeLe   *string  `json:"arreteeLe"`
	ArreteePar  string   `json:"arreteePar"`
	// Prises du jour demandé, une par horaire.
	Prises []Prise `json:"prises"`
}

// Prise est une prise prévue un jour à une heure, notée ou non.
type Prise struct {
	Heure  string `json:"heure"`
	Statut string `json:"statut"` // '' (à donner), administre, refuse, reporte
	Note   string `json:"note"`
	Le     string `json:"le"`
	Par    string `json:"par"`
	// Passee : l'heure prévue est passée ; une prise passée et pas
	// donnée est en retard.
	Passee bool `json:"passee"`
}

var reHeure = regexp.MustCompile(`^(\d{1,2})(?:\s*[h:]\s*(\d{2})?)?$`)

// lireHoraires transforme « 8h, 14h30 ; 20:00 » en [08:00 14:30 20:00].
func lireHoraires(s string) ([]string, error) {
	vus := map[string]bool{}
	var res []string
	for _, morceau := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '/' || r == '-' }) {
		for _, h := range strings.Fields(morceau) {
			m := reHeure.FindStringSubmatch(strings.ToLower(h))
			if m == nil {
				return nil, ErreurSaisie("Écrivez les heures de prise comme ceci : 8h, 14h, 20h.")
			}
			hh, _ := strconv.Atoi(m[1])
			mm := 0
			if m[2] != "" {
				mm, _ = strconv.Atoi(m[2])
			}
			if hh > 23 || mm > 59 {
				return nil, ErreurSaisie("L'heure " + h + " n'existe pas.")
			}
			v := fmt.Sprintf("%02d:%02d", hh, mm)
			if !vus[v] {
				vus[v] = true
				res = append(res, v)
			}
		}
	}
	if len(res) == 0 {
		return nil, ErreurSaisie("Indiquez au moins une heure de prise (par exemple 8h, 20h).")
	}
	if len(res) > 12 {
		return nil, ErreurSaisie("12 prises par jour au maximum.")
	}
	sort.Strings(res)
	return res, nil
}

func lireDate(champ, v string) (time.Time, error) {
	d, err := time.ParseInLocation(time.DateOnly, v, time.Local)
	if err != nil {
		return d, ErreurSaisie(champ + " n'est pas une date valide.")
	}
	return d, nil
}

// Prescrire ajoute une ligne au traitement d'un séjour en cours.
func Prescrire(db *sql.DB, sejourID int64, n NouvellePrescription, auteur string) (*Prescription, error) {
	if _, _, err := enCours(db, sejourID); err != nil {
		return nil, err
	}
	med, err := texte("Le médicament", n.Medicament, 1, 120)
	if err != nil {
		return nil, err
	}
	dose, err := texte("La dose", n.Dose, 1, 80)
	if err != nil {
		return nil, err
	}
	voie, err := texte("La voie", n.Voie, 0, 40)
	if err != nil {
		return nil, err
	}
	consignes, err := texte("Les consignes", n.Consignes, 0, 300)
	if err != nil {
		return nil, err
	}
	horaires, err := lireHoraires(n.Horaires)
	if err != nil {
		return nil, err
	}
	if n.ProduitID != nil {
		var ok bool
		if err := db.QueryRow(`SELECT actif FROM produits WHERE id = ?`, *n.ProduitID).Scan(&ok); errors.Is(err, sql.ErrNoRows) || (err == nil && !ok) {
			return nil, ErreurSaisie("Ce produit n'est plus dans la pharmacie.")
		} else if err != nil {
			return nil, err
		}
	}
	debut := Aujourdhui()
	if n.Debut != "" {
		d, err := lireDate("La date de début", n.Debut)
		if err != nil {
			return nil, err
		}
		if d.Before(maintenant().AddDate(0, 0, -7)) || d.After(maintenant().AddDate(0, 0, 30)) {
			return nil, ErreurSaisie("La date de début doit être proche d'aujourd'hui.")
		}
		debut = d.Format(time.DateOnly)
	}
	var fin *string
	if n.Jours < 0 || n.Jours > 365 {
		return nil, ErreurSaisie("La durée doit être comprise entre 1 et 365 jours (ou vide : jusqu'à l'arrêt).")
	}
	if n.Jours > 0 {
		d, _ := time.ParseInLocation(time.DateOnly, debut, time.Local)
		f := d.AddDate(0, 0, n.Jours-1).Format(time.DateOnly)
		fin = &f
	}
	res, err := db.Exec(`INSERT INTO prescriptions_sejour (sejour_id, produit_id, medicament, dose, voie, horaires, debut, fin,
		consignes, prescrit_le, prescrit_par) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sejourID, n.ProduitID, med, dose, voie, strings.Join(horaires, ","), debut, fin, consignes, horodatage(), auteur)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return LirePrescription(db, id, "")
}

// Arreter arrête une ligne du traitement : les prises prévues après
// maintenant disparaissent du plan.
func Arreter(db *sql.DB, id int64, auteur string) (*Prescription, error) {
	p, sejour, err := prescription(db, id)
	if err != nil {
		return nil, err
	}
	if _, _, err := enCours(db, sejour); err != nil {
		return nil, err
	}
	if p.ArreteeLe != nil {
		return nil, ErreurSaisie("Ce traitement est déjà arrêté.")
	}
	if _, err := db.Exec(`UPDATE prescriptions_sejour SET arretee_le = ?, arretee_par = ? WHERE id = ? AND arretee_le IS NULL`,
		horodatage(), auteur, id); err != nil {
		return nil, err
	}
	return LirePrescription(db, id, "")
}

// NoterPrise note une prise du plan : administrée, refusée ou reportée.
func NoterPrise(db *sql.DB, prescriptionID int64, jour, heure, statut, note, auteur string) (*Prescription, error) {
	if _, ok := StatutsPrise[statut]; !ok {
		return nil, ErreurSaisie("Choisissez : administré, refusé ou reporté.")
	}
	n, err := texte("La note", note, 0, 200)
	if err != nil {
		return nil, err
	}
	if statut != "administre" && n == "" {
		return nil, ErreurSaisie("Écrivez pourquoi la prise est refusée ou reportée.")
	}
	p, sejour, err := prescription(db, prescriptionID)
	if err != nil {
		return nil, err
	}
	if _, _, err := enCours(db, sejour); err != nil {
		return nil, err
	}
	if !prevue(p, jour, heure) {
		return nil, ErreurSaisie("Cette prise n'est pas prévue au plan.")
	}
	if jour > Aujourdhui() {
		return nil, ErreurSaisie("On ne note pas une prise d'un jour à venir.")
	}
	tx, err := db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var avant string
	err = tx.QueryRow(`SELECT statut FROM administrations WHERE prescription_id = ? AND jour = ? AND heure = ?`,
		prescriptionID, jour, heure).Scan(&avant)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_, err = tx.Exec(`INSERT INTO administrations (prescription_id, jour, heure, statut, note, le, par) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			prescriptionID, jour, heure, statut, n, horodatage(), auteur)
	case err != nil:
	case avant != "reporte":
		return nil, ErreurSaisie("Cette prise est déjà notée.")
	default:
		_, err = tx.Exec(`UPDATE administrations SET statut = ?, note = ?, le = ?, par = ? WHERE prescription_id = ? AND jour = ? AND heure = ?`,
			statut, n, horodatage(), auteur, prescriptionID, jour, heure)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return LirePrescription(db, prescriptionID, jour)
}

// prevue dit si la prescription prévoit une prise ce jour à cette heure.
func prevue(p *Prescription, jour, heure string) bool {
	if jour < p.Debut || (p.Fin != nil && jour > *p.Fin) {
		return false
	}
	ok := false
	for _, h := range p.Horaires {
		ok = ok || h == heure
	}
	if !ok {
		return false
	}
	prise, err := time.ParseInLocation("2006-01-02 15:04", jour+" "+heure, time.Local)
	if err != nil {
		return false
	}
	// Le premier jour, les prises prévues plus d'une heure avant la
	// prescription ne sont pas dues.
	if prescrit, err := time.Parse(time.RFC3339, p.PrescritLe); err == nil && jour == p.Debut && jour == jourLocal(prescrit) &&
		prise.Before(prescrit.Add(-time.Hour)) {
		return false
	}
	if p.ArreteeLe != nil {
		arret, err := time.Parse(time.RFC3339, *p.ArreteeLe)
		return err == nil && prise.Before(arret)
	}
	return true
}

const colonnesPrescription = `id, sejour_id, medicament, dose, voie, horaires, debut, fin, consignes, prescrit_le, prescrit_par,
	arretee_le, arretee_par`

func scannerPrescription(s interface{ Scan(...any) error }) (*Prescription, int64, error) {
	var p Prescription
	var horaires string
	err := s.Scan(&p.ID, &p.SejourID, &p.Medicament, &p.Dose, &p.Voie, &horaires, &p.Debut, &p.Fin, &p.Consignes,
		&p.PrescritLe, &p.PrescritPar, &p.ArreteeLe, &p.ArreteePar)
	p.Horaires = strings.Split(horaires, ",")
	p.Prises = []Prise{}
	return &p, p.SejourID, err
}

func prescription(db *sql.DB, id int64) (*Prescription, int64, error) {
	p, sejour, err := scannerPrescription(db.QueryRow(`SELECT `+colonnesPrescription+` FROM prescriptions_sejour WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, ErrIntrouvable
	}
	return p, sejour, err
}

// LirePrescription renvoie une ligne du traitement, avec les prises du
// jour (aujourd'hui si jour est vide).
func LirePrescription(db *sql.DB, id int64, jour string) (*Prescription, error) {
	p, _, err := prescription(db, id)
	if err != nil {
		return nil, err
	}
	if jour == "" {
		jour = Aujourdhui()
	}
	if err := remplirPrises(db, []*Prescription{p}, jour); err != nil {
		return nil, err
	}
	return p, nil
}

// Traitement renvoie toutes les lignes du traitement d'un séjour, les
// plus récentes d'abord, avec les prises du jour demandé.
func Traitement(db *sql.DB, sejourID int64, jour string) ([]*Prescription, error) {
	rows, err := db.Query(`SELECT `+colonnesPrescription+` FROM prescriptions_sejour WHERE sejour_id = ?
		ORDER BY arretee_le IS NOT NULL, prescrit_le DESC, id DESC`, sejourID)
	if err != nil {
		return nil, err
	}
	res := []*Prescription{}
	for rows.Next() {
		p, _, err := scannerPrescription(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		res = append(res, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return res, remplirPrises(db, res, jour)
}

// remplirPrises ajoute à chaque prescription ses prises prévues le jour
// donné, avec ce qui a été noté.
func remplirPrises(db *sql.DB, l []*Prescription, jour string) error {
	now := maintenant()
	for _, p := range l {
		p.Prises = []Prise{}
		notees := map[string]Prise{}
		rows, err := db.Query(`SELECT heure, statut, note, le, par FROM administrations WHERE prescription_id = ? AND jour = ?`, p.ID, jour)
		if err != nil {
			return err
		}
		for rows.Next() {
			var x Prise
			if err := rows.Scan(&x.Heure, &x.Statut, &x.Note, &x.Le, &x.Par); err != nil {
				rows.Close()
				return err
			}
			notees[x.Heure] = x
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, h := range p.Horaires {
			x, notee := notees[h]
			if !notee {
				if !prevue(p, jour, h) {
					continue
				}
				x = Prise{Heure: h}
			}
			if t, err := time.ParseInLocation("2006-01-02 15:04", jour+" "+h, time.Local); err == nil {
				x.Passee = t.Before(now)
			}
			p.Prises = append(p.Prises, x)
		}
	}
	return nil
}

// ---------- Dossier de soins ----------

// NouvelleObservation est une entrée du dossier de soins.
type NouvelleObservation struct {
	Observation string               `json:"observation"`
	Soins       string               `json:"soins"`
	Constantes  *patients.Constantes `json:"constantes"` // nil : pas de constantes
}

// Observation est une entrée du dossier de soins.
type Observation struct {
	ID          int64                `json:"id"`
	Le          string               `json:"le"`
	Observation string               `json:"observation"`
	Soins       string               `json:"soins"`
	Constantes  *patients.Constantes `json:"constantes"`
	Par         string               `json:"par"`
	Role        string               `json:"role"`
}

// Observer ajoute une entrée au dossier de soins. Les constantes, si
// elles sont saisies, vont aussi dans le dossier du patient (courbes).
func Observer(db *sql.DB, sejourID int64, n NouvelleObservation, auteur, role string) (*Observation, error) {
	patient, _, err := enCours(db, sejourID)
	if err != nil {
		return nil, err
	}
	obs, err := texteLong("L'observation", n.Observation, 2000)
	if err != nil {
		return nil, err
	}
	soins, err := texteLong("Les soins réalisés", n.Soins, 1000)
	if err != nil {
		return nil, err
	}
	if obs == "" && soins == "" && n.Constantes == nil {
		return nil, ErreurSaisie("Écrivez une observation, des soins réalisés, ou saisissez des constantes vitales.")
	}
	var constantes *int64
	if n.Constantes != nil {
		c, err := patients.AjouterConstantes(db, patient, *n.Constantes, auteur)
		if err != nil {
			return nil, err
		}
		constantes = &c.ID
	}
	res, err := db.Exec(`INSERT INTO observations_sejour (sejour_id, le, observation, soins, constantes_id, par, role)
		VALUES (?, ?, ?, ?, ?, ?, ?)`, sejourID, horodatage(), obs, soins, constantes, auteur, role)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	l, err := listerObservations(db, `WHERE o.id = ?`, id)
	if err != nil {
		return nil, err
	}
	return &l[0], nil
}

// Observations renvoie le dossier de soins d'un séjour, le plus récent
// d'abord.
func Observations(db *sql.DB, sejourID int64) ([]Observation, error) {
	return listerObservations(db, `WHERE o.sejour_id = ? ORDER BY o.le DESC, o.id DESC`, sejourID)
}

func listerObservations(db *sql.DB, fin string, args ...any) ([]Observation, error) {
	rows, err := db.Query(`SELECT o.id, o.le, o.observation, o.soins, o.constantes_id, o.par, o.role, x.patient_id
		FROM observations_sejour o JOIN sejours x ON x.id = o.sejour_id `+fin, args...)
	if err != nil {
		return nil, err
	}
	res := []Observation{}
	var patient int64
	var avecConstantes []int
	ids := map[int]int64{}
	for rows.Next() {
		var o Observation
		var c *int64
		if err := rows.Scan(&o.ID, &o.Le, &o.Observation, &o.Soins, &c, &o.Par, &o.Role, &patient); err != nil {
			rows.Close()
			return nil, err
		}
		if c != nil {
			ids[len(res)] = *c
			avecConstantes = append(avecConstantes, len(res))
		}
		res = append(res, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(avecConstantes) == 0 {
		return res, nil
	}
	age, err := agePatient(db, patient)
	if err != nil {
		return nil, err
	}
	toutes, err := patients.HistoriqueConstantes(db, patient, age)
	if err != nil {
		return nil, err
	}
	parID := map[int64]*patients.Constantes{}
	for i := range toutes {
		parID[toutes[i].ID] = &toutes[i]
	}
	for _, i := range avecConstantes {
		res[i].Constantes = parID[ids[i]]
	}
	return res, nil
}

func agePatient(db *sql.DB, patient int64) (int, error) {
	p, err := patients.Lire(db, patient)
	if err != nil {
		return -1, err
	}
	return p.Age(maintenant()), nil
}

// ConstantesDuSejour renvoie les constantes du patient prises pendant le
// séjour, pour les courbes.
func ConstantesDuSejour(db *sql.DB, s *Sejour) ([]patients.Constantes, error) {
	toutes, err := patients.HistoriqueConstantes(db, s.Patient.ID, s.Patient.Age)
	if err != nil {
		return nil, err
	}
	res := []patients.Constantes{}
	for _, c := range toutes {
		if c.PriseLe >= s.AdmisLe && (s.SortiLe == nil || c.PriseLe <= *s.SortiLe) {
			res = append(res, c)
		}
	}
	return res, nil
}

// ---------- Frais du séjour ----------

// Frais est une ligne des frais d'hospitalisation : les journées passées
// dans un lit, à son prix figé à l'entrée dans le lit.
type Frais struct {
	Lit      string `json:"lit"`
	Service  string `json:"service"`
	Jours    int64  `json:"jours"`
	PrixJour int64  `json:"prixJour"`
}

// FraisSejour compte les journées de chaque lit. Une journée compte pour
// le lit où le patient se trouve à la fin de la journée ; le jour de la
// sortie compte (entré lundi, sorti mercredi = 3 journées).
func FraisSejour(q interface {
	Query(string, ...any) (*sql.Rows, error)
}, sejourID int64) ([]Frais, error) {
	rows, err := q.Query(`SELECT l.nom, s.nom, m.debut, m.fin, m.prix_jour FROM mouvements_lits m
		JOIN lits l ON l.id = m.lit_id JOIN services s ON s.id = m.service_id
		WHERE m.sejour_id = ? ORDER BY m.debut, m.id`, sejourID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type segment struct {
		f          Frais
		debut, fin time.Time
	}
	var segs []segment
	for rows.Next() {
		var sg segment
		var debut string
		var fin *string
		if err := rows.Scan(&sg.f.Lit, &sg.f.Service, &debut, &fin, &sg.f.PrixJour); err != nil {
			return nil, err
		}
		sg.debut, _ = time.Parse(time.RFC3339, debut)
		sg.fin = maintenant()
		if fin != nil {
			sg.fin, _ = time.Parse(time.RFC3339, *fin)
		}
		segs = append(segs, sg)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	res := []Frais{}
	for i, sg := range segs {
		n := int64(joursEntre(sg.debut, sg.fin))
		if i == len(segs)-1 {
			n++ // le dernier jour compte
		}
		if n <= 0 {
			continue
		}
		sg.f.Jours = n
		// Deux passages dans le même lit au même prix : une seule ligne.
		if k := len(res) - 1; k >= 0 && res[k].Lit == sg.f.Lit && res[k].PrixJour == sg.f.PrixJour {
			res[k].Jours += n
			continue
		}
		res = append(res, sg.f)
	}
	return res, nil
}

// joursEntre compte les changements de date locale entre deux instants.
func joursEntre(a, b time.Time) int {
	a, b = a.In(time.Local), b.In(time.Local)
	j0 := time.Date(a.Year(), a.Month(), a.Day(), 0, 0, 0, 0, time.Local)
	j1 := time.Date(b.Year(), b.Month(), b.Day(), 0, 0, 0, 0, time.Local)
	return int(j1.Sub(j0).Hours()/24 + 0.5)
}

// texteLong garde les retours à la ligne d'un texte (au plus une ligne
// vide de suite) et enlève les espaces en trop.
func texteLong(champ, v string, max int) (string, error) {
	var lignes []string
	vide := 0
	for _, l := range strings.Split(strings.ReplaceAll(v, "\r\n", "\n"), "\n") {
		l = strings.Join(strings.Fields(l), " ")
		if l == "" {
			vide++
			if vide > 1 {
				continue
			}
		} else {
			vide = 0
		}
		lignes = append(lignes, l)
	}
	v = strings.TrimSpace(strings.Join(lignes, "\n"))
	if utf8.RuneCountInString(v) > max {
		return "", ErreurSaisie(fmt.Sprintf("%s est trop long (%d caractères au maximum).", champ, max))
	}
	return v, nil
}
