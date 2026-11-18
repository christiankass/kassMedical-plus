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

	"github.com/christiankass/kassmedical-plus/internal/relais"
)

// Médecin en téléconsultation depuis chez lui : le serveur de la clinique
// vient chercher, chez le serveur en ligne, ce que le médecin y a demandé
// (package relais), le fait lui-même, puis renvoie la réponse.

// AttenteRelais est le temps que le serveur en ligne garde la demande de
// la clinique ouverte en attendant une demande d'un médecin.
const AttenteRelais = 25 * time.Second

// PriseRelais est ce que la clinique envoie pour prendre les demandes.
type PriseRelais struct {
	Clinique string `json:"clinique"`
}

// ReponsePriseRelais : les demandes des médecins, peut-être aucune.
type ReponsePriseRelais struct {
	Demandes []relais.Demande `json:"demandes"`
}

// RetourRelais porte la réponse de la clinique à une demande.
type RetourRelais struct {
	Clinique string         `json:"clinique"`
	Reponse  relais.Reponse `json:"reponse"`
}

// ErrRelaisAbsent : le serveur en ligne ne fait pas encore le relais.
var ErrRelaisAbsent = errors.New("le serveur en ligne ne relaie pas encore les médecins")

func posterEnLigne(ctx context.Context, client *http.Client, db *sql.DB, chemin string, corps any, delai time.Duration) ([]byte, error) {
	var adresse, cle string
	if err := db.QueryRow(`SELECT adresse, cle FROM synchro_etat WHERE id = 1`).Scan(&adresse, &cle); err != nil {
		return nil, err
	}
	if adresse == "" || cle == "" {
		return nil, ErrSansLiaison
	}
	cle, empreinte := SeparerCle(cle)
	if empreinte != "" {
		client = clientEpingle(client, empreinte)
	}
	brut, err := json.Marshal(corps)
	if err != nil {
		return nil, err
	}
	ctx, annuler := context.WithTimeout(ctx, delai)
	defer annuler()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(adresse, "/")+chemin, bytes.NewReader(brut))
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
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, errors.New("serveur en ligne injoignable (pas d'internet ?)")
	}
	defer rep.Body.Close()
	brut, err = io.ReadAll(io.LimitReader(rep.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if rep.StatusCode == http.StatusNotFound {
		return nil, ErrRelaisAbsent
	}
	if rep.StatusCode != http.StatusOK && rep.StatusCode != http.StatusNoContent {
		var e struct {
			Erreur string `json:"erreur"`
		}
		if json.Unmarshal(brut, &e) == nil && e.Erreur != "" {
			return nil, errors.New(e.Erreur)
		}
		return nil, fmt.Errorf("le serveur en ligne répond %d", rep.StatusCode)
	}
	return brut, nil
}

// PrendreRelais attend, chez le serveur en ligne, les demandes des
// médecins de la clinique (au plus AttenteRelais).
func PrendreRelais(ctx context.Context, client *http.Client, db *sql.DB, code string) ([]relais.Demande, error) {
	brut, err := posterEnLigne(ctx, client, db, "/api/synchro/relais", PriseRelais{Clinique: code}, AttenteRelais+20*time.Second)
	if err != nil {
		return nil, err
	}
	var r ReponsePriseRelais
	if err := json.Unmarshal(brut, &r); err != nil {
		return nil, fmt.Errorf("réponse illisible du serveur en ligne : %w", err)
	}
	return r.Demandes, nil
}

// RepondreRelais renvoie au serveur en ligne la réponse à une demande.
func RepondreRelais(ctx context.Context, client *http.Client, db *sql.DB, code string, r relais.Reponse) error {
	_, err := posterEnLigne(ctx, client, db, "/api/synchro/relais/reponse", RetourRelais{Clinique: code, Reponse: r}, 30*time.Second)
	return err
}
