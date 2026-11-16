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

// Téléconsultation (V2, étape 6) : l'appel passe par le serveur en ligne.
// Le serveur de la clinique lui demande une invitation pour le médecin
// (ou pour un patient connecté à l'espace patient de la clinique), avec
// la clé de liaison.

// Invitation est ce que la clinique demande pour une personne.
type Invitation struct {
	Clinique    string `json:"clinique"`
	RendezVous  int64  `json:"rendezVous"`
	Role        string `json:"role"` // medecin, patient
	Nom         string `json:"nom"`
	Autre       string `json:"autre"`
	NomClinique string `json:"nomClinique"`
}

// ReponseInvitation est la réponse du serveur en ligne.
type ReponseInvitation struct {
	Jeton string `json:"jeton"`
}

// ErrSansLiaison : la clinique n'est pas reliée au serveur en ligne.
var ErrSansLiaison = errors.New("clinique non reliée au serveur en ligne")

// ErrAppelsAbsents : le serveur en ligne ne fait pas encore les appels
// (version d'avant la téléconsultation).
var ErrAppelsAbsents = errors.New("le serveur en ligne ne fait pas encore les appels")

// InviterAppel demande au serveur en ligne une invitation à l'appel et
// renvoie l'adresse complète de la page de l'appel.
func InviterAppel(ctx context.Context, client *http.Client, db *sql.DB, inv Invitation) (string, error) {
	var adresse, cle string
	if err := db.QueryRow(`SELECT adresse, cle FROM synchro_etat WHERE id = 1`).Scan(&adresse, &cle); err != nil {
		return "", err
	}
	if adresse == "" || cle == "" {
		return "", ErrSansLiaison
	}
	adresse = strings.TrimRight(adresse, "/")
	cle, empreinte := SeparerCle(cle)
	if empreinte != "" {
		client = clientEpingle(client, empreinte)
	}
	corps, err := json.Marshal(inv)
	if err != nil {
		return "", err
	}
	ctx, annuler := context.WithTimeout(ctx, 20*time.Second)
	defer annuler()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adresse+"/api/synchro/appel", bytes.NewReader(corps))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cle)
	req.Header.Set("Content-Type", "application/json")
	rep, err := client.Do(req)
	if errors.Is(err, ErrCertificat) {
		return "", ErrCertificat
	}
	if err != nil {
		return "", errors.New("serveur en ligne injoignable (pas d'internet ?)")
	}
	defer rep.Body.Close()
	brut, err := io.ReadAll(io.LimitReader(rep.Body, 1<<16))
	if err != nil {
		return "", err
	}
	if rep.StatusCode == http.StatusNotFound {
		return "", ErrAppelsAbsents
	}
	if rep.StatusCode != http.StatusOK {
		var e struct {
			Erreur string `json:"erreur"`
		}
		if json.Unmarshal(brut, &e) == nil && e.Erreur != "" {
			return "", errors.New(e.Erreur)
		}
		return "", fmt.Errorf("le serveur en ligne répond %d à la demande d'appel", rep.StatusCode)
	}
	var r ReponseInvitation
	if err := json.Unmarshal(brut, &r); err != nil || r.Jeton == "" {
		return "", fmt.Errorf("réponse illisible du serveur en ligne")
	}
	return adresse + "/#/appel/" + r.Jeton, nil
}
