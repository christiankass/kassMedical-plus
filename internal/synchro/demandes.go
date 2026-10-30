package synchro

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Paiement depuis l'espace patient en ligne (V2, étape 3).
//
// Le serveur en ligne n'a pas le jeton du compte de paiement de la
// clinique : il garde seulement la demande du patient (demandes_en_ligne,
// jamais recopiée). Le serveur de la clinique vient la chercher toutes les
// quelques secondes, l'envoie lui-même au prestataire avec la même
// référence, puis redit où elle en est. Une demande que la clinique n'a
// pas prise à temps (pas d'internet chez elle) est abandonnée : aucun
// téléphone ne sonnera plus tard sans que le patient s'y attende.

// DelaiPriseEnCharge est le temps laissé au serveur de la clinique pour
// prendre une nouvelle demande.
const DelaiPriseEnCharge = 2 * time.Minute

// Statuts propres aux demandes en ligne, en plus de ceux des paiements.
const (
	DemandeNouvelle = "nouvelle" // pas encore prise par la clinique
	DemandeRefusee  = "refusee"  // refusée par la clinique, rien n'a été demandé au téléphone
)

// MotifInjoignable est le motif d'une demande que la clinique n'a pas
// prise à temps.
const MotifInjoignable = "Le serveur de la clinique n'a pas pu être joint. Aucun argent n'a été demandé : réessayez plus tard ou payez à la caisse."

// DemandeEnLigne est une demande de paiement faite depuis l'espace
// patient en ligne.
type DemandeEnLigne struct {
	Reference string `json:"reference"`
	PatientID int64  `json:"patientId"`
	FactureID int64  `json:"factureId"`
	Telephone string `json:"telephone"`
	Montant   int64  `json:"montant"`
	Monnaie   string `json:"monnaie"`
	Statut    string `json:"statut"`
	Motif     string `json:"motif"`
	Operateur string `json:"operateur"` // nom affiché, donné par la clinique
	CreeLe    string `json:"creeLe"`
}

// EtatDemande est ce que le serveur de la clinique redit d'une demande.
type EtatDemande struct {
	Reference string `json:"reference"`
	Statut    string `json:"statut"`
	Motif     string `json:"motif"`
	Operateur string `json:"operateur"`
}

// statutsEtat sont les statuts que la clinique peut redire.
var statutsEtat = map[string]bool{"en_attente": true, "paye": true, "echoue": true, "a_verifier": true, DemandeRefusee: true}

// ErrDemandeEnCours : une demande attend déjà pour cette facture.
var ErrDemandeEnCours = errors.New("une demande attend déjà pour cette facture")

func horodatage() string { return time.Now().UTC().Format(time.RFC3339) }

// referenceAleatoire renvoie un identifiant UUID v4, comme ceux donnés au
// prestataire.
func referenceAleatoire() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// abandonner passe en « refusée » les nouvelles demandes que la clinique
// n'a pas prises à temps.
func abandonner(db *sql.DB) error {
	limite := time.Now().Add(-DelaiPriseEnCharge).UTC().Format(time.RFC3339)
	_, err := db.Exec(`UPDATE demandes_en_ligne SET statut = ?, motif = ?, modifie_le = ? WHERE statut = ? AND cree_le < ?`,
		DemandeRefusee, MotifInjoignable, horodatage(), DemandeNouvelle, limite)
	return err
}

// NouvelleDemandeEnLigne note la demande d'un patient sur le serveur en
// ligne. telephone est déjà au format du prestataire.
func NouvelleDemandeEnLigne(db *sql.DB, patientID, factureID int64, telephone string, montant int64, monnaie string, parHeure int) (DemandeEnLigne, error) {
	if err := abandonner(db); err != nil {
		return DemandeEnLigne{}, err
	}
	var n int
	depuis := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)
	if err := db.QueryRow(`SELECT count(*) FROM demandes_en_ligne WHERE patient_id = ? AND cree_le > ?`, patientID, depuis).
		Scan(&n); err != nil {
		return DemandeEnLigne{}, err
	}
	if n >= parHeure {
		return DemandeEnLigne{}, ErrTropDeDemandes
	}
	if err := db.QueryRow(`SELECT count(*) FROM demandes_en_ligne WHERE facture_id = ? AND statut IN ('nouvelle', 'en_attente')
		AND cree_le > ?`, factureID, time.Now().Add(-24*time.Hour).UTC().Format(time.RFC3339)).Scan(&n); err != nil {
		return DemandeEnLigne{}, err
	}
	if n > 0 {
		return DemandeEnLigne{}, ErrDemandeEnCours
	}
	d := DemandeEnLigne{Reference: referenceAleatoire(), PatientID: patientID, FactureID: factureID, Telephone: telephone,
		Montant: montant, Monnaie: monnaie, Statut: DemandeNouvelle, CreeLe: horodatage()}
	_, err := db.Exec(`INSERT INTO demandes_en_ligne (reference, patient_id, facture_id, telephone, montant, monnaie, statut, cree_le, modifie_le)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.Reference, patientID, factureID, telephone, montant, monnaie, d.Statut, d.CreeLe, d.CreeLe)
	return d, err
}

// ErrTropDeDemandes : trop de demandes du même patient en une heure.
var ErrTropDeDemandes = errors.New("trop de demandes en une heure")

const colonnesDemande = `reference, patient_id, facture_id, telephone, montant, monnaie, statut, motif, operateur, cree_le`

func scannerDemande(s interface{ Scan(...any) error }, d *DemandeEnLigne) error {
	return s.Scan(&d.Reference, &d.PatientID, &d.FactureID, &d.Telephone, &d.Montant, &d.Monnaie, &d.Statut, &d.Motif,
		&d.Operateur, &d.CreeLe)
}

// LireDemandeEnLigne renvoie une demande du patient (sql.ErrNoRows si elle
// n'est pas à lui).
func LireDemandeEnLigne(db *sql.DB, patientID int64, reference string) (DemandeEnLigne, error) {
	var d DemandeEnLigne
	if err := abandonner(db); err != nil {
		return d, err
	}
	err := scannerDemande(db.QueryRow(`SELECT `+colonnesDemande+` FROM demandes_en_ligne WHERE reference = ? AND patient_id = ?`,
		reference, patientID), &d)
	return d, err
}

// DemandeEnCours renvoie la dernière demande pas encore terminée d'une
// facture du patient, s'il y en a une.
func DemandeEnCours(db *sql.DB, patientID, factureID int64) (*DemandeEnLigne, error) {
	if err := abandonner(db); err != nil {
		return nil, err
	}
	var d DemandeEnLigne
	err := scannerDemande(db.QueryRow(`SELECT `+colonnesDemande+` FROM demandes_en_ligne
		WHERE patient_id = ? AND facture_id = ? AND statut IN ('nouvelle', 'en_attente', 'a_verifier') AND cree_le > ?
		ORDER BY cree_le DESC LIMIT 1`, patientID, factureID, time.Now().Add(-24*time.Hour).UTC().Format(time.RFC3339)), &d)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// EchangeDemandes est ce que le serveur de la clinique envoie : l'état
// des demandes qu'il a prises.
type EchangeDemandes struct {
	Clinique string        `json:"clinique"`
	Etats    []EtatDemande `json:"etats"`
}

// ReponseDemandes est la réponse du serveur en ligne : les demandes pas
// encore terminées.
type ReponseDemandes struct {
	Demandes []DemandeEnLigne `json:"demandes"`
}

// EchangerDemandes (côté serveur en ligne) note les états redits par la
// clinique et renvoie les demandes qu'elle doit traiter ou suivre.
func EchangerDemandes(db *sql.DB, etats []EtatDemande) (ReponseDemandes, error) {
	rep := ReponseDemandes{Demandes: []DemandeEnLigne{}}
	for _, e := range etats {
		if !statutsEtat[e.Statut] {
			continue
		}
		// Ce que dit la clinique l'emporte : si elle a pris la demande
		// juste avant son abandon, le téléphone a bien sonné.
		if _, err := db.Exec(`UPDATE demandes_en_ligne SET statut = ?, motif = ?, operateur = ?, modifie_le = ? WHERE reference = ?`,
			e.Statut, tronquer(e.Motif, 300), tronquer(e.Operateur, 60), horodatage(), e.Reference); err != nil {
			return rep, err
		}
	}
	if err := abandonner(db); err != nil {
		return rep, err
	}
	rows, err := db.Query(`SELECT `+colonnesDemande+` FROM demandes_en_ligne
		WHERE statut IN ('nouvelle', 'en_attente', 'a_verifier') AND cree_le > ? ORDER BY cree_le LIMIT 50`,
		time.Now().Add(-24*time.Hour).UTC().Format(time.RFC3339))
	if err != nil {
		return rep, err
	}
	defer rows.Close()
	for rows.Next() {
		var d DemandeEnLigne
		if err := scannerDemande(rows, &d); err != nil {
			return rep, err
		}
		rep.Demandes = append(rep.Demandes, d)
	}
	return rep, rows.Err()
}

func tronquer(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// DemandesEnLigne (côté clinique) redit au serveur en ligne l'état des
// demandes déjà prises et renvoie celles qui attendent. Sans liaison, ou
// face à un serveur en ligne d'avant l'étape 3, il ne renvoie rien.
func DemandesEnLigne(ctx context.Context, client *http.Client, db *sql.DB, code string, etats []EtatDemande) ([]DemandeEnLigne, error) {
	var adresse, cle string
	if err := db.QueryRow(`SELECT adresse, cle FROM synchro_etat WHERE id = 1`).Scan(&adresse, &cle); err != nil {
		return nil, err
	}
	if adresse == "" || cle == "" {
		return nil, nil
	}
	cle, empreinte := SeparerCle(cle)
	if empreinte != "" {
		client = clientEpingle(client, empreinte)
	}
	if etats == nil {
		etats = []EtatDemande{}
	}
	corps, err := json.Marshal(EchangeDemandes{Clinique: code, Etats: etats})
	if err != nil {
		return nil, err
	}
	ctx, annuler := context.WithTimeout(ctx, 30*time.Second)
	defer annuler()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(adresse, "/")+"/api/synchro/demandes", bytes.NewReader(corps))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cle)
	req.Header.Set("Content-Type", "application/json")
	rep, err := client.Do(req)
	if errors.Is(err, ErrCertificat) {
		return nil, ErrCertificat
	}
	if err != nil {
		return nil, errors.New("serveur en ligne injoignable (pas d'internet ?)")
	}
	defer rep.Body.Close()
	if rep.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	brut, err := io.ReadAll(io.LimitReader(rep.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if rep.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("le serveur en ligne répond %d aux demandes de paiement", rep.StatusCode)
	}
	var r ReponseDemandes
	if err := json.Unmarshal(brut, &r); err != nil {
		return nil, fmt.Errorf("réponse illisible du serveur en ligne : %w", err)
	}
	return r.Demandes, nil
}
