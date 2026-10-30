// Package paiement relie la clinique à son prestataire de paiement mobile
// (V2, étape 1).
//
// Choix de christian (30/10/2026) : l'argent va directement sur le compte
// marchand de chaque clinique, jamais sur celui de kassMedical+, et la
// clinique paie les frais. La clinique saisit dans Paramètres le jeton
// d'accès de son compte ; kassMedical+ ne fait que transmettre les
// demandes de paiement.
//
// Le serveur de la clinique parle lui-même au prestataire et demande où
// en est chaque paiement : il lui faut internet au moment du paiement,
// mais pas d'adresse joignable depuis internet.
package paiement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/christiankass/kassmedical-plus/internal/pays"
)

// Modes du compte : l'essai gratuit du prestataire (aucun argent réel)
// ou le vrai compte.
const (
	ModeEssai = "essai"
	ModeReel  = "reel"
)

// PawaPay est le seul prestataire pour l'instant.
const PawaPay = "pawapay"

// Statuts d'un paiement.
const (
	StatutEnAttente = "en_attente"
	StatutPaye      = "paye"
	StatutEchoue    = "echoue"
	// StatutAVerifier : pas de réponse après DelaiConfirmation. Jamais
	// « payé » sans confirmation ; on peut encore redemander l'état.
	StatutAVerifier = "a_verifier"
)

// DelaiConfirmation est le temps laissé au patient pour valider sur son
// téléphone.
const DelaiConfirmation = 5 * time.Minute

// ErreurSaisie est une erreur à montrer telle quelle.
type ErreurSaisie string

func (e ErreurSaisie) Error() string { return string(e) }

// ErrPasDeCompte : la clinique n'a pas encore enregistré son compte.
var ErrPasDeCompte = errors.New("pas de compte de paiement")

// ErrIntrouvable : ce paiement n'existe pas.
var ErrIntrouvable = errors.New("paiement introuvable")

// Compte est le compte de la clinique, sans son jeton.
type Compte struct {
	Configure   bool        `json:"configure"`
	Prestataire string      `json:"prestataire"`
	Mode        string      `json:"mode"`
	JetonFin    string      `json:"jetonFin"` // 4 derniers caractères, pour le reconnaître
	Entreprise  string      `json:"entreprise"`
	Operateurs  []Operateur `json:"operateurs"`
	VerifieLe   string      `json:"verifieLe"`
	ModifiePar  string      `json:"modifiePar"`
	// EspacePatient : les patients peuvent payer leurs factures depuis
	// leur espace patient (V2, étape 3).
	EspacePatient bool `json:"espacePatient"`
}

// LireCompte renvoie le compte enregistré (Configure faux s'il n'y en a pas).
func LireCompte(db *sql.DB) (Compte, error) {
	c := Compte{Operateurs: []Operateur{}}
	var jeton, operateurs string
	err := db.QueryRow(`SELECT prestataire, mode, jeton, entreprise, operateurs, verifie_le, modifie_par
		FROM paiement_compte WHERE id = 1`).
		Scan(&c.Prestataire, &c.Mode, &jeton, &c.Entreprise, &operateurs, &c.VerifieLe, &c.ModifiePar)
	if errors.Is(err, sql.ErrNoRows) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.Configure = true
	c.JetonFin = finJeton(jeton)
	_ = json.Unmarshal([]byte(operateurs), &c.Operateurs)
	if c.EspacePatient, err = EspacePatient(db); err != nil {
		return c, err
	}
	return c, nil
}

// EspacePatient dit si les patients peuvent payer depuis leur espace.
// Le réglage est recopié sur le serveur en ligne : il se lit aussi là-bas,
// où le compte de paiement n'existe pas.
func EspacePatient(db *sql.DB) (bool, error) {
	var oui bool
	// La base de kassMedical+ (serveur en ligne) a un compte de paiement
	// mais pas de table clinique.
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'clinique'`).Scan(&n); err != nil || n == 0 {
		return false, err
	}
	err := db.QueryRow(`SELECT paiement_patients FROM clinique LIMIT 1`).Scan(&oui)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return oui, err
}

// OuvrirEspacePatient permet (ou non) aux patients de payer depuis leur
// espace. Il faut d'abord le compte de paiement.
func OuvrirEspacePatient(db *sql.DB, oui bool) error {
	if oui {
		if _, _, err := jeton(db); errors.Is(err, ErrPasDeCompte) {
			return ErreurSaisie("Enregistrez d'abord le compte de paiement de la clinique.")
		} else if err != nil {
			return err
		}
	}
	_, err := db.Exec(`UPDATE clinique SET paiement_patients = ?`, oui)
	return err
}

func finJeton(j string) string {
	if len(j) <= 8 {
		return ""
	}
	return j[len(j)-4:]
}

// jeton renvoie le jeton et le mode enregistrés.
func jeton(db *sql.DB) (string, string, error) {
	var j, mode string
	err := db.QueryRow(`SELECT jeton, mode FROM paiement_compte WHERE id = 1`).Scan(&j, &mode)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrPasDeCompte
	}
	return j, mode, err
}

// ClientDe renvoie le client du compte enregistré.
func ClientDe(db *sql.DB) (*Client, string, error) {
	j, mode, err := jeton(db)
	if err != nil {
		return nil, "", err
	}
	return NouveauClient(mode, j), mode, nil
}

// paysDe renvoie le pays de la clinique.
func paysDe(db *sql.DB) (pays.Pays, error) {
	var code string
	if err := db.QueryRow(`SELECT pays FROM clinique LIMIT 1`).Scan(&code); err != nil {
		return pays.Pays{}, err
	}
	p, ok := pays.Trouver(code)
	if !ok {
		return p, ErreurSaisie("Le pays de la clinique n'est pas renseigné. Demandez à l'administrateur kassMedical+ de le fixer.")
	}
	return p, nil
}

// Enregistrer vérifie le jeton auprès du prestataire puis enregistre le
// compte. Un jeton vide garde celui déjà enregistré (pour revérifier le
// compte), à condition de ne pas changer de mode : le jeton de l'essai et
// celui du vrai compte sont différents.
func Enregistrer(ctx context.Context, db *sql.DB, mode, nouveauJeton, auteur string) (Compte, error) {
	return EnregistrerPour(ctx, db, mode, nouveauJeton, auteur, "")
}

// EnregistrerPour fait comme Enregistrer, pour le compte d'un pays donné
// (code à deux lettres) : celui de kassMedical+ sur le serveur en ligne,
// qui n'est pas une clinique. Vide : le pays de la clinique.
func EnregistrerPour(ctx context.Context, db *sql.DB, mode, nouveauJeton, auteur, codePays string) (Compte, error) {
	if mode != ModeEssai && mode != ModeReel {
		return Compte{}, ErreurSaisie("Choisissez « Essai » ou « Vrai compte ».")
	}
	nouveauJeton = strings.TrimSpace(nouveauJeton)
	if nouveauJeton == "" {
		ancien, ancienMode, err := jeton(db)
		if errors.Is(err, ErrPasDeCompte) {
			return Compte{}, ErreurSaisie("Collez le jeton d'accès donné par pawaPay.")
		}
		if err != nil {
			return Compte{}, err
		}
		if ancienMode != mode {
			return Compte{}, ErreurSaisie("En changeant de mode, collez le jeton de ce mode : celui de l'essai et celui du vrai compte sont différents.")
		}
		nouveauJeton = ancien
	}
	if len(nouveauJeton) < 20 || strings.ContainsFunc(nouveauJeton, unicode.IsSpace) {
		return Compte{}, ErreurSaisie("Ce jeton ne ressemble pas à un jeton pawaPay. Copiez-le en entier depuis votre tableau de bord pawaPay.")
	}
	var p pays.Pays
	if codePays != "" {
		var ok bool
		if p, ok = pays.Trouver(codePays); !ok {
			return Compte{}, ErreurSaisie("Choisissez le pays du compte pawaPay.")
		}
	} else {
		var err error
		if p, err = paysDe(db); err != nil {
			return Compte{}, err
		}
	}
	conf, err := NouveauClient(mode, nouveauJeton).Configuration(ctx, p.Code3)
	if err != nil {
		return Compte{}, traduire(err)
	}
	operateurs, _ := json.Marshal(conf.Operateurs)
	maintenant := time.Now().UTC().Format(time.RFC3339)
	if _, err := db.Exec(`INSERT INTO paiement_compte (id, prestataire, mode, jeton, entreprise, operateurs, verifie_le, modifie_le, modifie_par)
		VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET prestataire = excluded.prestataire, mode = excluded.mode, jeton = excluded.jeton,
			entreprise = excluded.entreprise, operateurs = excluded.operateurs, verifie_le = excluded.verifie_le,
			modifie_le = excluded.modifie_le, modifie_par = excluded.modifie_par`,
		PawaPay, mode, nouveauJeton, conf.Entreprise, string(operateurs), maintenant, maintenant, auteur); err != nil {
		return Compte{}, err
	}
	return LireCompte(db)
}

// Retirer efface le compte (et son jeton). Les paiements passés restent ;
// les patients ne peuvent plus payer depuis leur espace.
func Retirer(db *sql.DB) error {
	if _, err := db.Exec(`DELETE FROM paiement_compte`); err != nil {
		return err
	}
	return OuvrirEspacePatient(db, false)
}

// traduire change une erreur du prestataire en message pour le directeur.
func traduire(err error) error {
	var e *ErreurPawaPay
	switch {
	case errors.Is(err, ErrJetonRefuse):
		return ErreurSaisie("pawaPay refuse ce jeton. Vérifiez que vous avez copié le jeton en entier, et qu'il correspond au mode choisi (essai ou vrai compte).")
	case errors.Is(err, ErrInjoignable):
		return ErreurSaisie("pawaPay ne répond pas. Vérifiez que le serveur de la clinique a internet, puis réessayez.")
	case errors.Is(err, ErrNumero):
		return ErreurSaisie("pawaPay ne reconnaît pas ce numéro de téléphone. Vérifiez-le (exemple : 0812345678).")
	case errors.As(err, &e):
		return ErreurSaisie("pawaPay a refusé la demande : " + e.Message)
	}
	return err
}

// Paiement est une demande de paiement envoyée à un téléphone.
type Paiement struct {
	ID           int64  `json:"id"`
	Reference    string `json:"reference"`
	Objet        string `json:"objet"`
	Mode         string `json:"mode"`
	Montant      int64  `json:"montant"`
	Monnaie      string `json:"monnaie"`
	Telephone    string `json:"telephone"`
	Operateur    string `json:"operateur"`
	NomOperateur string `json:"nomOperateur"`
	Statut       string `json:"statut"`
	Motif        string `json:"motif"`
	RefOperateur string `json:"refOperateur"`
	CreeLe       string `json:"creeLe"`
	CreePar      string `json:"creePar"`
	TermineLe    string `json:"termineLe"`
	FactureID    int64  `json:"factureId"`
	Valeur       int64  `json:"valeur"`     // porté sur la facture, en monnaie principale
	PaiementID   int64  `json:"paiementId"` // reçu R26- fait à la confirmation
}

// Telephone met un numéro au format attendu par le prestataire :
// l'indicatif du pays puis le numéro, chiffres seuls (243812345678).
func Telephone(numero, indicatif string) (string, error) {
	var b strings.Builder
	for _, r := range numero {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	n := b.String()
	ind := strings.TrimPrefix(indicatif, "+")
	switch {
	case strings.HasPrefix(n, "00"):
		n = n[2:]
	case strings.HasPrefix(strings.TrimSpace(numero), "+"):
	case strings.HasPrefix(n, ind) && len(n) > len(ind)+7:
	case strings.HasPrefix(n, "0"):
		n = ind + n[1:]
	default:
		n = ind + n
	}
	if len(n) < 10 || len(n) > 15 {
		return "", ErreurSaisie("Ce numéro de téléphone est incomplet. Exemple : 0812345678.")
	}
	return n, nil
}

// TelephoneDe met un numéro au format du prestataire, avec l'indicatif
// du pays de la clinique.
func TelephoneDe(db *sql.DB, numero string) (string, error) {
	p, err := paysDe(db)
	if err != nil {
		return "", err
	}
	return Telephone(numero, p.Indicatif)
}

// Essayer envoie un paiement d'essai au téléphone donné : le directeur
// vérifie ainsi que l'argent arrive bien sur le compte de la clinique.
func Essayer(ctx context.Context, db *sql.DB, numero string, montant int64, monnaie, auteur string) (Paiement, error) {
	if montant <= 0 {
		return Paiement{}, ErreurSaisie("Indiquez le montant du paiement d'essai.")
	}
	return Demander(ctx, db, Demande{Objet: "essai", Telephone: numero, Montant: montant, Monnaie: monnaie, Auteur: auteur})
}

// Demande est une demande de paiement à envoyer à un téléphone.
type Demande struct {
	Objet      string // essai, facture
	Telephone  string // tel que saisi
	Montant    int64  // dans la monnaie demandée au patient
	Monnaie    string
	Auteur     string
	FactureID  int64   // facture réglée (objet facture)
	CaissierID int64   // caissier qui a fait la demande (0 : le patient, depuis son espace)
	Valeur     int64   // montant porté sur la facture, en monnaie principale
	Taux       float64 // taux du jour, pour une monnaie secondaire
	// Pays est le pays du téléphone (vide : celui de la clinique) et
	// Message le nom montré au payeur (vide : le nom de la clinique).
	Pays    *pays.Pays
	Message string
	// Reference est l'identifiant à donner au prestataire. Vide : une
	// nouvelle. Une demande faite sur le serveur en ligne garde la sienne.
	Reference string
}

// ErrDejaEnAttente : une demande attend déjà la validation du patient
// pour cette facture.
var ErrDejaEnAttente = ErreurSaisie("Une demande Mobile Money attend déjà la validation du patient pour cette facture.")

// Demander envoie une demande de paiement au téléphone du patient.
func Demander(ctx context.Context, db *sql.DB, dem Demande) (Paiement, error) {
	client, mode, err := ClientDe(db)
	if errors.Is(err, ErrPasDeCompte) {
		return Paiement{}, ErreurSaisie("Enregistrez d'abord le compte de paiement de la clinique (Paramètres > Paiement mobile).")
	}
	if err != nil {
		return Paiement{}, err
	}
	var p pays.Pays
	if dem.Pays != nil {
		p = *dem.Pays
	} else if p, err = paysDe(db); err != nil {
		return Paiement{}, err
	}
	if dem.Monnaie != p.Monnaie && (dem.Monnaie == "" || dem.Monnaie != p.MonnaieSecondaire) {
		return Paiement{}, ErreurSaisie("Choisissez la monnaie du paiement.")
	}
	if dem.Montant <= 0 {
		return Paiement{}, ErreurSaisie("Indiquez le montant du paiement.")
	}
	tel, err := Telephone(dem.Telephone, p.Indicatif)
	if err != nil {
		return Paiement{}, err
	}
	pred, err := client.Predire(ctx, tel)
	if err != nil {
		return Paiement{}, traduire(err)
	}
	nomClinique := dem.Message
	if nomClinique == "" {
		_ = db.QueryRow(`SELECT nom FROM clinique LIMIT 1`).Scan(&nomClinique)
	}
	if dem.Reference == "" {
		dem.Reference = nouvelleReference()
	}
	d := Depot{Reference: dem.Reference, Telephone: pred.Telephone, Operateur: pred.Operateur,
		Montant: dem.Montant, Monnaie: dem.Monnaie, Message: nomClinique}
	if d.Telephone == "" {
		d.Telephone = tel
	}
	var facture, caissier any
	if dem.FactureID != 0 {
		facture = dem.FactureID
	}
	if dem.CaissierID != 0 {
		caissier = dem.CaissierID
	}
	if dem.Taux == 0 {
		dem.Taux = 1
	}
	maintenant := time.Now().UTC().Format(time.RFC3339)
	// La demande est notée avant d'être envoyée : si la réponse se perd,
	// on retrouve le paiement par sa référence.
	res, err := db.Exec(`INSERT INTO paiements_mobiles (reference, objet, mode, montant, monnaie, telephone, operateur, statut,
		cree_le, cree_par, facture_id, caissier_id, valeur, taux)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.Reference, dem.Objet, mode, d.Montant, d.Monnaie, d.Telephone,
		d.Operateur, StatutEnAttente, maintenant, dem.Auteur, facture, caissier, dem.Valeur, dem.Taux)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return Paiement{}, ErrDejaEnAttente
	}
	if err != nil {
		return Paiement{}, err
	}
	id, _ := res.LastInsertId()
	etat, err := client.Demander(ctx, d)
	if err != nil {
		var e *ErreurPawaPay
		if errors.As(err, &e) {
			// Refus net : rien n'a été demandé au patient.
			_ = noter(db, id, Etat{Statut: StatutEchoue, Motif: e.Message})
			return Paiement{}, traduire(err)
		}
		// Réponse perdue : la demande est peut-être partie. On garde le
		// paiement en attente, son état sera redemandé.
		return Lire(db, id)
	}
	if err := noter(db, id, etat); err != nil {
		return Paiement{}, err
	}
	return Lire(db, id)
}

// EnAttente renvoie les demandes pas encore terminées (en attente ou à
// vérifier depuis moins d'un jour), pour les suivre même quand plus
// personne ne regarde l'écran.
func EnAttente(db *sql.DB) ([]int64, error) {
	depuis := time.Now().Add(-24 * time.Hour).UTC().Format(time.RFC3339)
	rows, err := db.Query(`SELECT id FROM paiements_mobiles WHERE statut IN ('en_attente', 'a_verifier') AND cree_le >= ?
		ORDER BY id`, depuis)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var l []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		l = append(l, id)
	}
	return l, rows.Err()
}

// Actualiser redemande au prestataire l'état d'un paiement pas encore
// terminé. Après DelaiConfirmation sans réponse, il passe « à vérifier ».
func Actualiser(ctx context.Context, db *sql.DB, id int64) (Paiement, error) {
	p, err := Lire(db, id)
	if err != nil {
		return p, err
	}
	if p.Statut != StatutEnAttente && p.Statut != StatutAVerifier {
		return p, nil
	}
	client, mode, err := ClientDe(db)
	if err != nil || mode != p.Mode {
		// Compte retiré ou changé depuis : on ne peut plus demander.
		return p, nil
	}
	etat, err := client.Suivre(ctx, p.Reference)
	if err != nil {
		etat = Etat{Statut: StatutEnAttente}
	}
	if etat.Statut == StatutEnAttente {
		cree, _ := time.Parse(time.RFC3339, p.CreeLe)
		if time.Since(cree) < DelaiConfirmation || p.Statut == StatutAVerifier {
			return p, nil
		}
		etat.Statut = StatutAVerifier
	}
	if err := noter(db, id, etat); err != nil {
		return p, err
	}
	return Lire(db, id)
}

func noter(db *sql.DB, id int64, e Etat) error {
	var termine any
	if e.Statut == StatutPaye || e.Statut == StatutEchoue {
		termine = time.Now().UTC().Format(time.RFC3339)
	}
	_, err := db.Exec(`UPDATE paiements_mobiles SET statut = ?, motif = ?, ref_operateur = ?, termine_le = ? WHERE id = ?`,
		e.Statut, e.Motif, e.RefOperateur, termine, id)
	return err
}

const colonnes = `id, reference, objet, mode, montant, monnaie, telephone, operateur, statut, motif, ref_operateur,
	cree_le, cree_par, coalesce(termine_le, ''), coalesce(facture_id, 0), valeur, coalesce(paiement_id, 0)`

func scanner(s interface{ Scan(...any) error }, p *Paiement) error {
	return s.Scan(&p.ID, &p.Reference, &p.Objet, &p.Mode, &p.Montant, &p.Monnaie, &p.Telephone, &p.Operateur, &p.Statut,
		&p.Motif, &p.RefOperateur, &p.CreeLe, &p.CreePar, &p.TermineLe, &p.FactureID, &p.Valeur, &p.PaiementID)
}

// Lire renvoie un paiement.
func Lire(db *sql.DB, id int64) (Paiement, error) {
	var p Paiement
	err := scanner(db.QueryRow(`SELECT `+colonnes+` FROM paiements_mobiles WHERE id = ?`, id), &p)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrIntrouvable
	}
	p.NomOperateur = nomOperateur(db, p.Operateur)
	return p, err
}

// ParReference renvoie le paiement qui porte cette référence.
func ParReference(db *sql.DB, reference string) (Paiement, error) {
	var p Paiement
	err := scanner(db.QueryRow(`SELECT `+colonnes+` FROM paiements_mobiles WHERE reference = ?`, reference), &p)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrIntrouvable
	}
	p.NomOperateur = nomOperateur(db, p.Operateur)
	return p, err
}

// Essais renvoie les derniers paiements d'essai, du plus récent au plus
// ancien.
func Essais(db *sql.DB, n int) ([]Paiement, error) {
	return liste(db, `objet = 'essai' ORDER BY id DESC LIMIT ?`, n)
}

func liste(db *sql.DB, condition string, args ...any) ([]Paiement, error) {
	rows, err := db.Query(`SELECT `+colonnes+` FROM paiements_mobiles WHERE `+condition, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	l := []Paiement{}
	for rows.Next() {
		var p Paiement
		if err := scanner(rows, &p); err != nil {
			return nil, err
		}
		l = append(l, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range l {
		l[i].NomOperateur = nomOperateur(db, l[i].Operateur)
	}
	return l, nil
}

// DeLaFacture renvoie les demandes faites pour une facture, la plus
// récente d'abord.
func DeLaFacture(db *sql.DB, factureID int64) ([]Paiement, error) {
	return liste(db, `facture_id = ? ORDER BY id DESC`, factureID)
}

// nomOperateur donne le nom lisible d'un opérateur (M-Pesa…), d'après la
// liste reçue du prestataire.
func nomOperateur(db *sql.DB, code string) string {
	c, err := LireCompte(db)
	if err == nil {
		for _, o := range c.Operateurs {
			if o.Code == code {
				return o.Nom
			}
		}
	}
	return code
}
