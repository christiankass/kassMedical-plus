package synchro

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Abonnement payé en ligne (V2, étape 4) : le directeur paie depuis le
// serveur de la clinique, qui transmet la demande au serveur en ligne
// (seul à avoir le jeton du compte pawaPay de kassMedical+).

// ErrPasLiee : la clinique n'est pas reliée au serveur en ligne.
var ErrPasLiee = errors.New("pas de liaison")

// ErreurEnLigne est un refus expliqué par le serveur en ligne, à montrer
// tel quel.
type ErreurEnLigne string

func (e ErreurEnLigne) Error() string { return string(e) }

// DemandeAbonnement est la demande de paiement envoyée au serveur en ligne.
type DemandeAbonnement struct {
	Clinique  string `json:"clinique"`
	Mois      int    `json:"mois"`
	Telephone string `json:"telephone"`
	Auteur    string `json:"auteur"`
}

// SuiviAbonnement est la réponse du serveur en ligne : le paiement et
// l'état de l'abonnement, à jour.
type SuiviAbonnement struct {
	Paiement   json.RawMessage `json:"paiement"`
	Abonnement json.RawMessage `json:"abonnement"`
}

// appelerEnLigne envoie une requête signée de la clé de liaison au
// serveur en ligne et lit sa réponse.
func appelerEnLigne(ctx context.Context, client *http.Client, db *sql.DB, methode, chemin string, corps, rep any) error {
	var adresse, cle string
	if err := db.QueryRow(`SELECT adresse, cle FROM synchro_etat WHERE id = 1`).Scan(&adresse, &cle); err != nil {
		return err
	}
	if adresse == "" || cle == "" {
		return ErrPasLiee
	}
	cle, empreinte := SeparerCle(cle)
	if empreinte != "" {
		client = clientEpingle(client, empreinte)
	}
	var b io.Reader
	if corps != nil {
		brut, err := json.Marshal(corps)
		if err != nil {
			return err
		}
		b = bytes.NewReader(brut)
	}
	ctx, annuler := context.WithTimeout(ctx, time.Minute)
	defer annuler()
	req, err := http.NewRequestWithContext(ctx, methode, strings.TrimRight(adresse, "/")+chemin, b)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cle)
	req.Header.Set("Content-Type", "application/json")
	r, err := client.Do(req)
	if errors.Is(err, ErrCertificat) {
		return ErrCertificat
	}
	if err != nil {
		return ErreurEnLigne("Le serveur en ligne de kassMedical+ ne répond pas. Vérifiez la connexion internet, puis réessayez.")
	}
	defer r.Body.Close()
	brut, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if r.StatusCode == http.StatusNotFound && !bytes.Contains(brut, []byte(`"erreur"`)) {
		return ErreurEnLigne("Le serveur en ligne n'est pas encore à jour pour le paiement de l'abonnement.")
	}
	if r.StatusCode >= 300 {
		var e struct {
			Erreur string `json:"erreur"`
		}
		if json.Unmarshal(brut, &e) == nil && e.Erreur != "" {
			return ErreurEnLigne(e.Erreur)
		}
		return fmt.Errorf("le serveur en ligne répond %d", r.StatusCode)
	}
	return json.Unmarshal(brut, rep)
}

// PayerAbonnement demande au serveur en ligne d'envoyer la demande de
// paiement au téléphone du directeur.
func PayerAbonnement(ctx context.Context, client *http.Client, db *sql.DB, d DemandeAbonnement) (SuiviAbonnement, error) {
	var s SuiviAbonnement
	err := appelerEnLigne(ctx, client, db, http.MethodPost, "/api/synchro/abonnement", d, &s)
	if err == nil && len(s.Abonnement) > 0 {
		err = NoterAbonnement(db, s.Abonnement)
	}
	return s, err
}

// SuivreAbonnement redemande au serveur en ligne où en est un paiement.
func SuivreAbonnement(ctx context.Context, client *http.Client, db *sql.DB, code, reference string) (SuiviAbonnement, error) {
	var s SuiviAbonnement
	err := appelerEnLigne(ctx, client, db, http.MethodPost, "/api/synchro/abonnement/suivi",
		map[string]string{"clinique": code, "reference": reference}, &s)
	if err == nil && len(s.Abonnement) > 0 {
		err = NoterAbonnement(db, s.Abonnement)
	}
	return s, err
}
