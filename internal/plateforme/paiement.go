package plateforme

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/paiement"
	"github.com/christiankass/kassmedical-plus/internal/pays"
)

// Abonnement payé en ligne (V2, étape 4).
//
// Le directeur d'une clinique paie son abonnement kassMedical+ par Mobile
// Money depuis Paramètres. Sa demande passe par le serveur de la clinique
// puis par le serveur en ligne, seul à avoir le jeton du compte pawaPay de
// kassMedical+ : l'argent arrive sur le compte de kassMedical+. Quand
// pawaPay confirme, la date de fin de l'abonnement est repoussée d'autant
// de mois, une seule fois.
//
// Choix de christian (30/10/2026) : une clinique dont l'abonnement est
// fini n'est jamais suspendue toute seule. Le directeur et l'administrateur
// sont prévenus ; la suspension reste à la main.

// MoisPossibles sont les durées qu'on peut payer d'un coup.
var MoisPossibles = []int{1, 3, 6, 12}

// JoursAvantFin est le nombre de jours avant la fin où l'on prévient.
const JoursAvantFin = 7

// ErreurSaisie est une erreur à montrer telle quelle.
type ErreurSaisie string

func (e ErreurSaisie) Error() string { return string(e) }

// DefinirTarif fixe le prix par mois d'une clinique et son dernier jour
// payé (pour un paiement reçu autrement ; vide = pas de date).
func (p *Plateforme) DefinirTarif(code string, prix int64, devise, payeJusqua string) error {
	if prix < 0 || prix > 1_000_000_000 {
		return ErreurSaisie("Prix invalide.")
	}
	if !DeviseValide(devise) {
		return ErreurSaisie("Devise inconnue.")
	}
	if payeJusqua != "" {
		if _, err := time.Parse("2006-01-02", payeJusqua); err != nil {
			return ErreurSaisie("Date de fin invalide.")
		}
	}
	res, err := p.DB.Exec(`UPDATE abonnements SET prix = ?, devise = ?, paye_jusqua = ? WHERE code = ?`, prix, devise, payeJusqua, code)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrAbonnement
	}
	return nil
}

// EtatAbonnement est ce que la clinique sait de son abonnement : il part
// avec chaque réponse à ses envois.
type EtatAbonnement struct {
	Prix       int64  `json:"prix"`
	Devise     string `json:"devise"`
	PayeJusqua string `json:"payeJusqua"`
	Groupe     bool   `json:"groupe"`   // payé avec le groupe, pas ici
	Paiement   bool   `json:"paiement"` // paiement en ligne possible
	Mois       []int  `json:"mois"`
}

// Etat renvoie l'état de l'abonnement à montrer à la clinique.
func (p *Plateforme) Etat(a Abonnement) EtatAbonnement {
	e := EtatAbonnement{Prix: a.Prix, Devise: a.Devise, PayeJusqua: a.PayeJusqua, Groupe: a.GroupeID != nil, Mois: MoisPossibles}
	if c, err := paiement.LireCompte(p.DB); err == nil {
		e.Paiement = c.Configure && a.Prix > 0 && a.GroupeID == nil
	}
	return e
}

// PaysDuCompte renvoie le pays du compte pawaPay de kassMedical+.
func (p *Plateforme) PaysDuCompte() string {
	var code string
	if err := p.DB.QueryRow(`SELECT pays FROM paiement_compte WHERE id = 1`).Scan(&code); err != nil {
		return ""
	}
	return code
}

// EnregistrerCompte vérifie et enregistre le compte pawaPay de
// kassMedical+, ouvert dans le pays donné.
func (p *Plateforme) EnregistrerCompte(ctx context.Context, mode, jeton, auteur, codePays string) (paiement.Compte, error) {
	c, err := paiement.EnregistrerPour(ctx, p.DB, mode, jeton, auteur, codePays)
	if err != nil {
		return c, err
	}
	_, err = p.DB.Exec(`UPDATE paiement_compte SET pays = ? WHERE id = 1`, codePays)
	return c, err
}

// PayerAbonnement envoie au téléphone du directeur la demande de paiement
// de mois mois d'abonnement. paysClinique est le pays de la clinique (son
// téléphone et sa monnaie).
func (p *Plateforme) PayerAbonnement(ctx context.Context, code string, mois int, telephone, paysClinique, auteur string) (paiement.Paiement, error) {
	a, err := p.LireAbonnement(code)
	if err != nil {
		return paiement.Paiement{}, err
	}
	if a.GroupeID != nil {
		return paiement.Paiement{}, ErreurSaisie("Cette clinique fait partie d'un groupe : l'abonnement se paie avec le groupe. Contactez kassMedical+.")
	}
	if a.Prix <= 0 {
		return paiement.Paiement{}, ErreurSaisie("Le prix de l'abonnement n'est pas encore fixé. Contactez kassMedical+.")
	}
	valide := false
	for _, m := range MoisPossibles {
		valide = valide || m == mois
	}
	if !valide {
		return paiement.Paiement{}, ErreurSaisie("Choisissez le nombre de mois à payer.")
	}
	pc, ok := pays.Trouver(paysClinique)
	if !ok {
		return paiement.Paiement{}, ErreurSaisie("Le pays de la clinique n'est pas renseigné.")
	}
	if a.Devise != pc.Monnaie && a.Devise != pc.MonnaieSecondaire {
		return paiement.Paiement{}, ErreurSaisie("Le prix de l'abonnement est dans une monnaie que le Mobile Money de votre pays ne prend pas. Contactez kassMedical+.")
	}
	var enCours int
	if err := p.DB.QueryRow(`SELECT count(*) FROM paiements_mobiles WHERE clinique = ? AND statut = 'en_attente'`, code).Scan(&enCours); err != nil {
		return paiement.Paiement{}, err
	}
	if enCours > 0 {
		return paiement.Paiement{}, ErreurSaisie("Un paiement de l'abonnement attend déjà la validation sur le téléphone.")
	}
	pm, err := paiement.Demander(ctx, p.DB, paiement.Demande{Objet: "abonnement", Telephone: telephone, Montant: a.Prix * int64(mois),
		Monnaie: a.Devise, Auteur: auteur, Pays: &pc, Message: "kassMedical+"})
	if errors.Is(err, paiement.ErrPasDeCompte) {
		return pm, ErreurSaisie("Le paiement en ligne de l'abonnement n'est pas encore ouvert. Contactez kassMedical+.")
	}
	if err != nil || pm.ID == 0 {
		return pm, err
	}
	if _, err := p.DB.Exec(`UPDATE paiements_mobiles SET clinique = ?, mois = ? WHERE id = ?`, code, mois, pm.ID); err != nil {
		return pm, err
	}
	if _, err := p.Crediter(pm.ID); err != nil {
		return pm, err
	}
	return paiement.Lire(p.DB, pm.ID)
}

// SuivreAbonnement redemande où en est un paiement de la clinique et
// repousse la fin de l'abonnement s'il est confirmé.
func (p *Plateforme) SuivreAbonnement(ctx context.Context, code, reference string) (paiement.Paiement, error) {
	pm, err := paiement.ParReference(p.DB, reference)
	if err != nil {
		return pm, err
	}
	var proprietaire string
	if err := p.DB.QueryRow(`SELECT clinique FROM paiements_mobiles WHERE id = ?`, pm.ID).Scan(&proprietaire); err != nil {
		return pm, err
	}
	if proprietaire != code {
		return paiement.Paiement{}, paiement.ErrIntrouvable
	}
	if pm, err = paiement.Actualiser(ctx, p.DB, pm.ID); err != nil {
		return pm, err
	}
	_, err = p.Crediter(pm.ID)
	return pm, err
}

// SuivreTout suit les paiements d'abonnement pas encore terminés, et
// rattrape ceux qui sont confirmés sans avoir repoussé la date de fin.
func (p *Plateforme) SuivreTout(ctx context.Context) error {
	ids, err := paiement.EnAttente(p.DB)
	if err != nil {
		return err
	}
	rows, err := p.DB.Query(`SELECT id FROM paiements_mobiles WHERE objet = 'abonnement' AND statut = 'paye' AND credite_le IS NULL`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if _, err := paiement.Actualiser(ctx, p.DB, id); err != nil {
			return err
		}
		if _, err := p.Crediter(id); err != nil {
			return err
		}
	}
	return nil
}

// Crediter repousse la fin de l'abonnement d'un paiement confirmé, une
// seule fois, et renvoie la nouvelle date de fin (vide s'il n'y avait
// rien à faire). Les mois payés partent du lendemain du dernier jour
// payé, ou d'aujourd'hui si l'abonnement était déjà fini.
func (p *Plateforme) Crediter(id int64) (string, error) {
	tx, err := p.DB.Begin()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	var (
		code, statut, objet string
		mois                int
		credite             sql.NullString
	)
	if err := tx.QueryRow(`SELECT clinique, statut, objet, mois, credite_le FROM paiements_mobiles WHERE id = ?`, id).
		Scan(&code, &statut, &objet, &mois, &credite); err != nil {
		return "", err
	}
	if objet != "abonnement" || statut != paiement.StatutPaye || credite.Valid || code == "" || mois <= 0 {
		return "", nil
	}
	var fin string
	if err := tx.QueryRow(`SELECT paye_jusqua FROM abonnements WHERE code = ?`, code).Scan(&fin); err != nil {
		return "", err
	}
	nouvelle := Prolonger(fin, mois, time.Now())
	if _, err := tx.Exec(`UPDATE abonnements SET paye_jusqua = ? WHERE code = ?`, nouvelle, code); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`UPDATE paiements_mobiles SET credite_le = ? WHERE id = ?`, time.Now().UTC().Format(time.RFC3339), id); err != nil {
		return "", err
	}
	return nouvelle, tx.Commit()
}

// Prolonger renvoie le nouveau dernier jour payé après mois mois de plus.
func Prolonger(fin string, mois int, maintenant time.Time) string {
	aujourdhui := time.Date(maintenant.Year(), maintenant.Month(), maintenant.Day(), 0, 0, 0, 0, time.UTC)
	debut := aujourdhui
	if f, err := time.Parse("2006-01-02", fin); err == nil && !f.Before(aujourdhui) {
		debut = f.AddDate(0, 0, 1)
	}
	return debut.AddDate(0, mois, -1).Format("2006-01-02")
}

// PaiementsAbonnement renvoie les derniers paiements d'une clinique (ou
// de toutes, code vide), du plus récent au plus ancien.
func (p *Plateforme) PaiementsAbonnement(code string, n int) ([]PaiementAbonnement, error) {
	q := `SELECT reference, clinique, mois, montant, monnaie, telephone, statut, motif, cree_le, cree_par, coalesce(credite_le, '')
		FROM paiements_mobiles WHERE objet = 'abonnement'`
	args := []any{}
	if code != "" {
		q += ` AND clinique = ?`
		args = append(args, code)
	}
	q += ` ORDER BY cree_le DESC, id DESC LIMIT ?`
	args = append(args, n)
	rows, err := p.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	l := []PaiementAbonnement{}
	for rows.Next() {
		var x PaiementAbonnement
		if err := rows.Scan(&x.Reference, &x.Clinique, &x.Mois, &x.Montant, &x.Monnaie, &x.Telephone, &x.Statut, &x.Motif,
			&x.CreeLe, &x.CreePar, &x.CrediteLe); err != nil {
			return nil, err
		}
		l = append(l, x)
	}
	return l, rows.Err()
}

// PaiementAbonnement est un paiement d'abonnement reçu (ou tenté).
type PaiementAbonnement struct {
	Reference string `json:"reference"`
	Clinique  string `json:"clinique"`
	Mois      int    `json:"mois"`
	Montant   int64  `json:"montant"`
	Monnaie   string `json:"monnaie"`
	Telephone string `json:"telephone"`
	Statut    string `json:"statut"`
	Motif     string `json:"motif"`
	CreeLe    string `json:"creeLe"`
	CreePar   string `json:"creePar"`
	CrediteLe string `json:"crediteLe"`
}
