// Package appel fait passer les appels de téléconsultation (V2, étape 6)
// par le serveur en ligne de kassMedical+.
//
// L'image et le son vont directement d'un appareil à l'autre quand c'est
// possible (WebRTC). Le serveur en ligne sert seulement à :
//   - mettre les deux appareils en relation (messages de « signalisation »
//     gardés en mémoire, jamais écrits sur le disque) ;
//   - relayer l'image et le son quand les deux appareils ne peuvent pas
//     se joindre directement (relais TURN, logiciel libre pion/turn,
//     intégré au programme : rien d'autre à installer sur le VPS).
//
// Rien n'est enregistré : ni l'image, ni le son.
package appel

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Rôles dans un appel.
const (
	Medecin = "medecin"
	Patient = "patient"
)

// DureeJeton est la durée de validité d'une invitation à l'appel.
const DureeJeton = 4 * time.Hour

// Jeton est l'invitation d'une personne à l'appel d'une téléconsultation.
// Il est signé par le serveur en ligne : personne ne peut le fabriquer ni
// le modifier, et il ne donne accès qu'à cet appel-là.
type Jeton struct {
	Clinique    string `json:"c"`
	RendezVous  int64  `json:"r"`
	Role        string `json:"q"` // medecin, patient
	Nom         string `json:"n"` // nom de la personne invitée
	Autre       string `json:"a"` // nom de l'autre personne
	NomClinique string `json:"k"`
	Expire      int64  `json:"e"` // secondes depuis 1970
}

// Salle est la clé de l'appel : une par rendez-vous de chaque clinique.
func (j Jeton) Salle() string { return j.Clinique + "/" + itoa(j.RendezVous) }

// ErrJeton : invitation fausse ou périmée.
var ErrJeton = errors.New("invitation à l'appel invalide ou périmée")

// Signer fabrique le texte du jeton : données, point, signature.
func (s *Service) Signer(j Jeton) string {
	if j.Expire == 0 {
		j.Expire = s.maintenant().Add(DureeJeton).Unix()
	}
	brut, _ := json.Marshal(j)
	donnees := base64.RawURLEncoding.EncodeToString(brut)
	return donnees + "." + s.signature(donnees)
}

func (s *Service) signature(donnees string) string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte("appel:" + donnees))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// Lire vérifie le jeton et renvoie ce qu'il contient.
func (s *Service) Lire(texte string) (Jeton, error) {
	var j Jeton
	donnees, sig, ok := strings.Cut(texte, ".")
	if !ok || !hmac.Equal([]byte(sig), []byte(s.signature(donnees))) {
		return j, ErrJeton
	}
	brut, err := base64.RawURLEncoding.DecodeString(donnees)
	if err != nil || json.Unmarshal(brut, &j) != nil {
		return j, ErrJeton
	}
	if j.Expire < s.maintenant().Unix() || (j.Role != Medecin && j.Role != Patient) || j.Clinique == "" || j.RendezVous <= 0 {
		return j, ErrJeton
	}
	return j, nil
}

// chargerSecret lit la clé de signature, ou la crée au premier démarrage.
// Elle reste sur le serveur en ligne : un redémarrage (mise à jour)
// n'invalide pas les invitations en cours.
func chargerSecret(dossier string) ([]byte, error) {
	chemin := filepath.Join(dossier, "appels.cle")
	if b, err := os.ReadFile(chemin); err == nil {
		if s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b))); err == nil && len(s) >= 32 {
			return s, nil
		}
	}
	s := make([]byte, 32)
	if _, err := rand.Read(s); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(chemin, []byte(base64.StdEncoding.EncodeToString(s)+"\n"), 0o600); err != nil {
		return nil, err
	}
	return s, nil
}

func itoa(n int64) string {
	b, _ := json.Marshal(n)
	return string(b)
}
