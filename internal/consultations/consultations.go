// Package consultations gère la consultation médicale : le médecin note
// la plainte, l'examen et la conduite à tenir, pose un ou plusieurs
// diagnostics CIM-10, demande des examens ou l'avis d'un confrère, puis
// clôture la consultation, qui ne peut alors plus changer.
//
// Seul le médecin qui a ouvert une consultation peut l'écrire ; tout
// médecin de la clinique peut la lire.
package consultations

import (
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/christiankass/kassmedical-plus/internal/laboratoire"
	"github.com/christiankass/kassmedical-plus/internal/parametres"
	"github.com/christiankass/kassmedical-plus/internal/patients"
	"github.com/christiankass/kassmedical-plus/internal/pharmacie"
	"github.com/christiankass/kassmedical-plus/internal/roles"
)

// ErreurSaisie est une erreur due à la saisie, montrable telle quelle.
type ErreurSaisie = parametres.ErreurSaisie

// ErrIntrouvable signale une consultation, un examen ou un avis inconnu.
var ErrIntrouvable = errors.New("introuvable")

// ErrPasAuteur signale qu'un médecin veut modifier la consultation d'un
// confrère.
var ErrPasAuteur = errors.New("pas l'auteur")

// maintenant est remplacée dans les tests.
var maintenant = time.Now

func horodatage() string { return maintenant().UTC().Format(time.RFC3339) }

// Patient résume le patient en tête de consultation.
type Patient struct {
	ID         int64  `json:"id"`
	Numero     string `json:"numero"`
	NomComplet string `json:"nomComplet"`
	Sexe       string `json:"sexe"`
	Age        int    `json:"age"` // -1 si inconnu
}

// Sections sont les parties écrites de la consultation.
type Sections struct {
	Plainte          string `json:"plainte"`          // motif, plainte principale
	Histoire         string `json:"histoire"`         // histoire de la maladie
	Interrogatoire   string `json:"interrogatoire"`   // revue des appareils
	ExamenPhysique   string `json:"examenPhysique"`   // examen clinique
	Soins            string `json:"soins"`            // soins faits sur place
	Conduite         string `json:"conduite"`         // conduite à tenir
	OrdonnanceSortie string `json:"ordonnanceSortie"` // traitement de sortie
}

// tailleMax est la longueur maximale d'une section, en caractères.
const tailleMax = 10000

func (s *Sections) nettoyer() error {
	for _, v := range []*string{&s.Plainte, &s.Histoire, &s.Interrogatoire, &s.ExamenPhysique, &s.Soins, &s.Conduite, &s.OrdonnanceSortie} {
		*v = strings.TrimSpace(*v)
		if utf8.RuneCountInString(*v) > tailleMax {
			return ErreurSaisie("Une partie de la consultation est trop longue (10 000 caractères au maximum).")
		}
	}
	return nil
}

// Diagnostic est un diagnostic posé lors de la consultation. Le code
// CIM-10 est vide pour un diagnostic écrit en texte libre.
type Diagnostic struct {
	Code      string `json:"code"`
	Libelle   string `json:"libelle"`
	Principal bool   `json:"principal"`
}

// DemandeExamen est un examen de laboratoire ou d'imagerie demandé.
type DemandeExamen struct {
	ID         int64  `json:"id"`
	Type       string `json:"type"` // labo, imagerie
	Code       string `json:"code"`
	Libelle    string `json:"libelle"`
	Famille    string `json:"famille"`
	Urgent     bool   `json:"urgent"`
	Note       string `json:"note"`
	Statut     string `json:"statut"` // demande, annule
	DemandeLe  string `json:"demandeLe"`
	DemandePar string `json:"demandePar"`
	// Ce qu'en a fait le laboratoire ; les résultats n'y sont qu'une fois
	// validés.
	Laboratoire laboratoire.Rendu `json:"laboratoire"`
}

// Avis est l'avis demandé à un confrère.
type Avis struct {
	ID             int64   `json:"id"`
	ConsultationID int64   `json:"consultationId"`
	DemandeurID    int64   `json:"demandeurId"`
	Demandeur      string  `json:"demandeur"`
	MedecinID      int64   `json:"medecinId"`
	Medecin        string  `json:"medecin"`
	Question       string  `json:"question"`
	Reponse        string  `json:"reponse"`
	DemandeLe      string  `json:"demandeLe"`
	ReponduLe      *string `json:"reponduLe"`
	Patient        Patient `json:"patient"`
}

// Consultation est une consultation complète.
type Consultation struct {
	ID        int64   `json:"id"`
	Patient   Patient `json:"patient"`
	PassageID *int64  `json:"passageId"`
	MedecinID int64   `json:"medecinId"`
	Medecin   string  `json:"medecin"`
	Statut    string  `json:"statut"` // ouverte, cloturee
	Sections
	CommenceLe  string          `json:"commenceLe"`
	ModifieLe   string          `json:"modifieLe"`
	ClotureLe   *string         `json:"clotureLe"`
	Diagnostics []Diagnostic    `json:"diagnostics"`
	Examens     []DemandeExamen `json:"examens"`
	Avis        []Avis          `json:"avis"`
}

// Resume est une ligne de liste : consultations d'un patient ou d'un
// médecin.
type Resume struct {
	ID         int64   `json:"id"`
	Patient    Patient `json:"patient"`
	Medecin    string  `json:"medecin"`
	MedecinID  int64   `json:"medecinId"`
	Statut     string  `json:"statut"`
	Plainte    string  `json:"plainte"`
	Diagnostic string  `json:"diagnostic"` // diagnostic principal
	Code       string  `json:"code"`
	CommenceLe string  `json:"commenceLe"`
	ClotureLe  *string `json:"clotureLe"`
}

// ---------- Ouverture ----------

// Commencer ouvre une consultation pour le patient, ou renvoie celle que
// ce médecin a déjà ouverte pour lui. Venant de la file d'attente
// (passageID), le patient y passe « en consultation ». Le booléen dit si
// la consultation vient d'être créée.
func Commencer(db *sql.DB, patientID int64, passageID *int64, medecinID int64) (*Consultation, bool, error) {
	var actif bool
	err := db.QueryRow(`SELECT actif FROM patients WHERE id = ?`, patientID).Scan(&actif)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, ErreurSaisie("Choisissez un patient dans la liste.")
	}
	if err != nil {
		return nil, false, err
	}
	if !actif {
		return nil, false, ErreurSaisie("Le dossier de ce patient est désactivé. Réactivez-le d'abord.")
	}

	tx, err := db.Begin()
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()

	var existante int64
	err = tx.QueryRow(`SELECT id FROM consultations WHERE patient_id = ? AND medecin_id = ? AND statut = 'ouverte'
		ORDER BY id DESC LIMIT 1`, patientID, medecinID).Scan(&existante)
	if err == nil {
		tx.Rollback()
		c, err := Lire(db, existante)
		return c, false, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}

	now := horodatage()
	if passageID != nil {
		var pid int64
		var statut string
		err := tx.QueryRow(`SELECT patient_id, statut FROM passages WHERE id = ?`, *passageID).Scan(&pid, &statut)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && pid != patientID) {
			return nil, false, ErreurSaisie("Ce passage n'est pas celui de ce patient.")
		}
		if err != nil {
			return nil, false, err
		}
		switch statut {
		case "attente":
			if _, err := tx.Exec(`UPDATE passages SET statut = 'consultation', appele_le = ? WHERE id = ?`, now, *passageID); err != nil {
				return nil, false, err
			}
		case "consultation":
		default:
			return nil, false, ErreurSaisie("Ce patient n'est plus dans la file d'attente.")
		}
	}
	res, err := tx.Exec(`INSERT INTO consultations (patient_id, passage_id, medecin_id, plainte, commence_le, modifie_le)
		VALUES (?, ?, ?, ?, ?, ?)`, patientID, passageID, medecinID, motifPassage(tx, passageID), now, now)
	if err != nil {
		return nil, false, err
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	c, err := Lire(db, id)
	return c, true, err
}

// motifPassage reprend le motif noté à l'accueil comme début de plainte.
func motifPassage(tx *sql.Tx, passageID *int64) string {
	if passageID == nil {
		return ""
	}
	var m string
	tx.QueryRow(`SELECT motif FROM passages WHERE id = ?`, *passageID).Scan(&m)
	return m
}

// ---------- Lecture ----------

const colonnes = `c.id, c.patient_id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe, p.date_naissance,
	c.passage_id, c.medecin_id, u.nom_complet, c.statut, c.plainte, c.histoire, c.interrogatoire,
	c.examen_physique, c.soins, c.conduite, c.ordonnance_sortie, c.commence_le, c.modifie_le, c.cloture_le
	FROM consultations c JOIN patients p ON p.id = c.patient_id JOIN utilisateurs u ON u.id = c.medecin_id`

func scanner(s interface{ Scan(...any) error }) (*Consultation, error) {
	var c Consultation
	var i patients.Identite
	err := s.Scan(&c.ID, &c.Patient.ID, &c.Patient.Numero, &i.Nom, &i.PostNom, &i.Prenom, &c.Patient.Sexe, &i.DateNaissance,
		&c.PassageID, &c.MedecinID, &c.Medecin, &c.Statut, &c.Plainte, &c.Histoire, &c.Interrogatoire,
		&c.ExamenPhysique, &c.Soins, &c.Conduite, &c.OrdonnanceSortie, &c.CommenceLe, &c.ModifieLe, &c.ClotureLe)
	if err != nil {
		return nil, err
	}
	completer(&c.Patient, i)
	return &c, nil
}

func completer(p *Patient, i patients.Identite) {
	p.NomComplet = i.NomComplet()
	p.Age = i.Age(maintenant())
}

// Lire renvoie une consultation avec ses diagnostics, examens et avis.
func Lire(db *sql.DB, id int64) (*Consultation, error) {
	c, err := scanner(db.QueryRow(`SELECT `+colonnes+` WHERE c.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if c.Diagnostics, err = diagnostics(db, id); err != nil {
		return nil, err
	}
	if c.Examens, err = examens(db, id); err != nil {
		return nil, err
	}
	c.Avis, err = listerAvis(db, `WHERE a.consultation_id = ? ORDER BY a.id`, id)
	return c, err
}

func diagnostics(db *sql.DB, id int64) ([]Diagnostic, error) {
	rows, err := db.Query(`SELECT code, libelle, principal FROM diagnostics WHERE consultation_id = ? ORDER BY ordre`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Diagnostic{}
	for rows.Next() {
		var d Diagnostic
		if err := rows.Scan(&d.Code, &d.Libelle, &d.Principal); err != nil {
			return nil, err
		}
		res = append(res, d)
	}
	return res, rows.Err()
}

func examens(db *sql.DB, id int64) ([]DemandeExamen, error) {
	rows, err := db.Query(`SELECT id, type, code, libelle, famille, urgent, note, statut, demande_le, demande_par
		FROM demandes_examens WHERE consultation_id = ? ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []DemandeExamen{}
	for rows.Next() {
		var e DemandeExamen
		if err := rows.Scan(&e.ID, &e.Type, &e.Code, &e.Libelle, &e.Famille, &e.Urgent, &e.Note, &e.Statut,
			&e.DemandeLe, &e.DemandePar); err != nil {
			return nil, err
		}
		e.Laboratoire = laboratoire.Rendu{Etat: "a_prendre", Resultats: []laboratoire.Resultat{}, Images: []laboratoire.Image{}}
		res = append(res, e)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	rendus, err := laboratoire.RendusConsultation(db, id)
	if err != nil {
		return nil, err
	}
	for i := range res {
		if r, ok := rendus[res[i].ID]; ok {
			res[i].Laboratoire = r
		}
	}
	return res, nil
}

// ouverteDe vérifie que la consultation existe, est ouverte et appartient
// à ce médecin.
func ouverteDe(db *sql.DB, id, medecinID int64) error {
	var auteur int64
	var statut string
	err := db.QueryRow(`SELECT medecin_id, statut FROM consultations WHERE id = ?`, id).Scan(&auteur, &statut)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrIntrouvable
	}
	if err != nil {
		return err
	}
	if auteur != medecinID {
		return ErrPasAuteur
	}
	if statut != "ouverte" {
		return ErreurSaisie("Cette consultation est clôturée : elle ne peut plus être modifiée.")
	}
	return nil
}

// ---------- Écriture ----------

// Enregistrer remplace les parties écrites de la consultation.
func Enregistrer(db *sql.DB, id, medecinID int64, s Sections) error {
	if err := ouverteDe(db, id, medecinID); err != nil {
		return err
	}
	if err := s.nettoyer(); err != nil {
		return err
	}
	_, err := db.Exec(`UPDATE consultations SET plainte = ?, histoire = ?, interrogatoire = ?, examen_physique = ?,
		soins = ?, conduite = ?, ordonnance_sortie = ?, modifie_le = ? WHERE id = ?`,
		s.Plainte, s.Histoire, s.Interrogatoire, s.ExamenPhysique, s.Soins, s.Conduite, s.OrdonnanceSortie,
		horodatage(), id)
	return err
}

// MaxDiagnostics est le nombre maximal de diagnostics d'une consultation.
const MaxDiagnostics = 10

// DefinirDiagnostics remplace les diagnostics de la consultation. Le
// libellé d'un code CIM-10 connu est toujours le libellé officiel. S'il
// n'y a pas de diagnostic principal, c'est le premier.
func DefinirDiagnostics(db *sql.DB, id, medecinID int64, l []Diagnostic) error {
	if err := ouverteDe(db, id, medecinID); err != nil {
		return err
	}
	if len(l) > MaxDiagnostics {
		return ErreurSaisie("Dix diagnostics au maximum.")
	}
	principal := -1
	vus := map[string]bool{}
	for i := range l {
		d := &l[i]
		d.Code = strings.ToUpper(strings.TrimSpace(d.Code))
		d.Libelle = strings.Join(strings.Fields(d.Libelle), " ")
		if d.Code != "" {
			lib, ok := codeCIM10(d.Code)
			if !ok {
				return ErreurSaisie("Le code CIM-10 « " + d.Code + " » n'est pas dans la liste. Écrivez le diagnostic en texte libre.")
			}
			d.Libelle = lib
		}
		if d.Libelle == "" {
			return ErreurSaisie("Un diagnostic est vide.")
		}
		if utf8.RuneCountInString(d.Libelle) > 200 {
			return ErreurSaisie("Un diagnostic est trop long (200 caractères au maximum).")
		}
		cle := d.Code + "|" + parametres.Cle(d.Libelle)
		if vus[cle] {
			return ErreurSaisie("Le diagnostic « " + d.Libelle + " » est en double.")
		}
		vus[cle] = true
		if d.Principal {
			if principal >= 0 {
				d.Principal = false
			} else {
				principal = i
			}
		}
	}
	if principal < 0 && len(l) > 0 {
		l[0].Principal = true
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM diagnostics WHERE consultation_id = ?`, id); err != nil {
		return err
	}
	for i, d := range l {
		if _, err := tx.Exec(`INSERT INTO diagnostics (consultation_id, code, libelle, principal, ordre) VALUES (?, ?, ?, ?, ?)`,
			id, d.Code, d.Libelle, d.Principal, i); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`UPDATE consultations SET modifie_le = ? WHERE id = ?`, horodatage(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// NouvelleDemande est un examen que le médecin demande. Code vide :
// examen écrit en texte libre (libellé obligatoire).
type NouvelleDemande struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Libelle string `json:"libelle"`
	Urgent  bool   `json:"urgent"`
	Note    string `json:"note"`
}

// DemanderExamen ajoute un examen à la consultation.
func DemanderExamen(db *sql.DB, id, medecinID int64, d NouvelleDemande, auteur string) (*DemandeExamen, error) {
	if err := ouverteDe(db, id, medecinID); err != nil {
		return nil, err
	}
	if d.Type != "labo" && d.Type != "imagerie" {
		return nil, ErreurSaisie("Choisissez laboratoire ou imagerie.")
	}
	e := DemandeExamen{Type: d.Type, Urgent: d.Urgent, Statut: "demande", DemandeLe: horodatage(), DemandePar: auteur}
	if d.Code != "" {
		ex, err := laboratoire.TrouverExamen(db, d.Type, d.Code)
		if errors.Is(err, laboratoire.ErrIntrouvable) {
			return nil, ErreurSaisie("Cet examen n'est pas dans la liste.")
		} else if err != nil {
			return nil, err
		}
		e.Code, e.Libelle, e.Famille = ex.Code, ex.Libelle, ex.Famille
	} else {
		e.Libelle = strings.Join(strings.Fields(d.Libelle), " ")
		if e.Libelle == "" {
			return nil, ErreurSaisie("Écrivez le nom de l'examen.")
		}
		if utf8.RuneCountInString(e.Libelle) > 200 {
			return nil, ErreurSaisie("Le nom de l'examen est trop long (200 caractères au maximum).")
		}
	}
	e.Note = strings.TrimSpace(d.Note)
	if utf8.RuneCountInString(e.Note) > 500 {
		return nil, ErreurSaisie("La note est trop longue (500 caractères au maximum).")
	}
	var deja int
	if err := db.QueryRow(`SELECT count(*) FROM demandes_examens WHERE consultation_id = ? AND statut = 'demande'
		AND type = ? AND libelle = ?`, id, e.Type, e.Libelle).Scan(&deja); err != nil {
		return nil, err
	}
	if deja > 0 {
		return nil, ErreurSaisie("Cet examen est déjà demandé.")
	}
	res, err := db.Exec(`INSERT INTO demandes_examens (consultation_id, patient_id, type, code, libelle, famille, urgent,
		note, demande_le, demande_par) SELECT ?, patient_id, ?, ?, ?, ?, ?, ?, ?, ? FROM consultations WHERE id = ?`,
		id, e.Type, e.Code, e.Libelle, e.Famille, e.Urgent, e.Note, e.DemandeLe, e.DemandePar, id)
	if err != nil {
		return nil, err
	}
	e.ID, _ = res.LastInsertId()
	return &e, nil
}

// AnnulerExamen annule un examen demandé (il n'est pas effacé).
func AnnulerExamen(db *sql.DB, id, medecinID, examenID int64) (*DemandeExamen, error) {
	if err := ouverteDe(db, id, medecinID); err != nil {
		return nil, err
	}
	l, err := examens(db, id)
	if err != nil {
		return nil, err
	}
	for _, e := range l {
		if e.ID != examenID {
			continue
		}
		if e.Statut != "demande" {
			return nil, ErreurSaisie("Cet examen est déjà annulé.")
		}
		if e.Laboratoire.AnalyseID != 0 {
			return nil, ErreurSaisie("Le laboratoire a déjà pris cet examen en charge : il ne s'annule plus.")
		}
		_, err := db.Exec(`UPDATE demandes_examens SET statut = 'annule' WHERE id = ?`, examenID)
		e.Statut = "annule"
		return &e, err
	}
	return nil, ErrIntrouvable
}

// ---------- Avis d'un confrère ----------

// DemanderAvis demande l'avis d'un autre médecin de la clinique. Il est
// possible même après la clôture.
func DemanderAvis(db *sql.DB, id, demandeurID, medecinID int64, question string) (*Avis, error) {
	var auteur int64
	err := db.QueryRow(`SELECT medecin_id FROM consultations WHERE id = ?`, id).Scan(&auteur)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIntrouvable
	}
	if err != nil {
		return nil, err
	}
	if auteur != demandeurID {
		return nil, ErrPasAuteur
	}
	if medecinID == demandeurID {
		return nil, ErreurSaisie("Choisissez un autre médecin que vous.")
	}
	var role string
	var actif bool
	err = db.QueryRow(`SELECT role, actif FROM utilisateurs WHERE id = ?`, medecinID).Scan(&role, &actif)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (!actif || roles.Role(role) != roles.Medecin)) {
		return nil, ErreurSaisie("Choisissez un médecin dans la liste.")
	}
	if err != nil {
		return nil, err
	}
	question = strings.TrimSpace(question)
	if question == "" {
		return nil, ErreurSaisie("Écrivez votre question.")
	}
	if utf8.RuneCountInString(question) > 2000 {
		return nil, ErreurSaisie("La question est trop longue (2 000 caractères au maximum).")
	}
	res, err := db.Exec(`INSERT INTO avis (consultation_id, demandeur_id, medecin_id, question, demande_le)
		VALUES (?, ?, ?, ?, ?)`, id, demandeurID, medecinID, question, horodatage())
	if err != nil {
		return nil, err
	}
	avisID, _ := res.LastInsertId()
	return LireAvis(db, avisID)
}

// RepondreAvis enregistre la réponse du médecin sollicité (une seule
// fois).
func RepondreAvis(db *sql.DB, avisID, medecinID int64, reponse string) (*Avis, error) {
	a, err := LireAvis(db, avisID)
	if err != nil {
		return nil, err
	}
	if a.MedecinID != medecinID {
		return nil, ErrPasAuteur
	}
	if a.ReponduLe != nil {
		return nil, ErreurSaisie("Vous avez déjà répondu à cette demande d'avis.")
	}
	reponse = strings.TrimSpace(reponse)
	if reponse == "" {
		return nil, ErreurSaisie("Écrivez votre réponse.")
	}
	if utf8.RuneCountInString(reponse) > 4000 {
		return nil, ErreurSaisie("La réponse est trop longue (4 000 caractères au maximum).")
	}
	if _, err := db.Exec(`UPDATE avis SET reponse = ?, repondu_le = ? WHERE id = ?`, reponse, horodatage(), avisID); err != nil {
		return nil, err
	}
	return LireAvis(db, avisID)
}

// LireAvis renvoie une demande d'avis.
func LireAvis(db *sql.DB, id int64) (*Avis, error) {
	l, err := listerAvis(db, `WHERE a.id = ?`, id)
	if err != nil {
		return nil, err
	}
	if len(l) == 0 {
		return nil, ErrIntrouvable
	}
	return &l[0], nil
}

// AvisRecus renvoie les demandes d'avis adressées à ce médecin : celles
// en attente de réponse, puis les 20 dernières auxquelles il a répondu.
func AvisRecus(db *sql.DB, medecinID int64) ([]Avis, error) {
	attente, err := listerAvis(db, `WHERE a.medecin_id = ? AND a.repondu_le IS NULL ORDER BY a.id`, medecinID)
	if err != nil {
		return nil, err
	}
	repondus, err := listerAvis(db, `WHERE a.medecin_id = ? AND a.repondu_le IS NOT NULL ORDER BY a.repondu_le DESC LIMIT 20`, medecinID)
	return append(attente, repondus...), err
}

func listerAvis(db *sql.DB, fin string, args ...any) ([]Avis, error) {
	rows, err := db.Query(`SELECT a.id, a.consultation_id, a.demandeur_id, d.nom_complet, a.medecin_id, m.nom_complet,
		a.question, a.reponse, a.demande_le, a.repondu_le, p.id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe,
		p.date_naissance
		FROM avis a JOIN utilisateurs d ON d.id = a.demandeur_id JOIN utilisateurs m ON m.id = a.medecin_id
		JOIN consultations c ON c.id = a.consultation_id JOIN patients p ON p.id = c.patient_id `+fin, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Avis{}
	for rows.Next() {
		var a Avis
		var i patients.Identite
		if err := rows.Scan(&a.ID, &a.ConsultationID, &a.DemandeurID, &a.Demandeur, &a.MedecinID, &a.Medecin,
			&a.Question, &a.Reponse, &a.DemandeLe, &a.ReponduLe, &a.Patient.ID, &a.Patient.Numero, &i.Nom, &i.PostNom,
			&i.Prenom, &a.Patient.Sexe, &i.DateNaissance); err != nil {
			return nil, err
		}
		completer(&a.Patient, i)
		res = append(res, a)
	}
	return res, rows.Err()
}

// ---------- Clôture ----------

// Cloturer termine la consultation : elle ne pourra plus être modifiée.
// Il faut au moins un diagnostic. Si sortir est vrai, le patient sort de
// la file d'attente.
func Cloturer(db *sql.DB, id, medecinID int64, sortir bool) error {
	if err := ouverteDe(db, id, medecinID); err != nil {
		return err
	}
	var nb int
	var passage *int64
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM diagnostics WHERE consultation_id = c.id), c.passage_id
		FROM consultations c WHERE c.id = ?`, id).Scan(&nb, &passage); err != nil {
		return err
	}
	if nb == 0 {
		return ErreurSaisie("Posez au moins un diagnostic avant de clôturer.")
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := horodatage()
	if _, err := tx.Exec(`UPDATE consultations SET statut = 'cloturee', cloture_le = ?, modifie_le = ? WHERE id = ?`,
		now, now, id); err != nil {
		return err
	}
	// L'ordonnance part à la pharmacie.
	if err := pharmacie.Emettre(tx, id, now); err != nil {
		return err
	}
	if sortir && passage != nil {
		if _, err := tx.Exec(`UPDATE passages SET statut = 'sorti', sorti_le = ? WHERE id = ? AND statut = 'consultation'`,
			now, *passage); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---------- Listes ----------

const colonnesResume = `c.id, c.patient_id, p.numero, p.nom, p.post_nom, p.prenom, p.sexe, p.date_naissance,
	u.nom_complet, c.medecin_id, c.statut, c.plainte, coalesce(d.libelle, ''), coalesce(d.code, ''), c.commence_le,
	c.cloture_le
	FROM consultations c JOIN patients p ON p.id = c.patient_id JOIN utilisateurs u ON u.id = c.medecin_id
	LEFT JOIN diagnostics d ON d.consultation_id = c.id AND d.principal = 1`

func listerResumes(db *sql.DB, fin string, args ...any) ([]Resume, error) {
	rows, err := db.Query(`SELECT `+colonnesResume+` `+fin, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	res := []Resume{}
	for rows.Next() {
		var r Resume
		var i patients.Identite
		if err := rows.Scan(&r.ID, &r.Patient.ID, &r.Patient.Numero, &i.Nom, &i.PostNom, &i.Prenom, &r.Patient.Sexe,
			&i.DateNaissance, &r.Medecin, &r.MedecinID, &r.Statut, &r.Plainte, &r.Diagnostic, &r.Code, &r.CommenceLe,
			&r.ClotureLe); err != nil {
			return nil, err
		}
		completer(&r.Patient, i)
		res = append(res, r)
	}
	return res, rows.Err()
}

// DuPatient renvoie les consultations d'un patient, la plus récente
// d'abord.
func DuPatient(db *sql.DB, patientID int64) ([]Resume, error) {
	return listerResumes(db, `WHERE c.patient_id = ? ORDER BY c.commence_le DESC, c.id DESC`, patientID)
}

// DuMedecin renvoie les consultations encore ouvertes de ce médecin, puis
// celles qu'il a clôturées depuis « depuis » (horodatage RFC 3339).
func DuMedecin(db *sql.DB, medecinID int64, depuis string) ([]Resume, error) {
	return listerResumes(db, `WHERE c.medecin_id = ? AND (c.statut = 'ouverte' OR c.cloture_le >= ?)
		ORDER BY c.statut = 'cloturee', c.commence_le DESC`, medecinID, depuis)
}

// DebutDuJour renvoie l'horodatage du début de la journée locale.
func DebutDuJour() string {
	n := maintenant()
	return time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, n.Location()).UTC().Format(time.RFC3339)
}
