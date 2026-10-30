package synchro

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/christiankass/kassmedical-plus/internal/certificat"
)

// Etat est l'état de la liaison d'une clinique avec le serveur en ligne.
type Etat struct {
	Adresse         string `json:"adresse"`
	Liee            bool   `json:"liee"`
	Suspendue       bool   `json:"suspendue"`
	Motif           string `json:"motif"`
	DerniereSynchro string `json:"derniereSynchro"` // dernier envoi complet réussi
	DerniereErreur  string `json:"derniereErreur"`
	EnAttente       int    `json:"enAttente"` // lignes pas encore envoyées
	// Groupe est le nom du groupe de la clinique, et Sites les autres
	// sites dont elle a reçu les dossiers (multi-sites).
	Groupe string        `json:"groupe"`
	Sites  []SitePartage `json:"sites"`
}

// LireEtat lit l'état de la liaison.
func LireEtat(db *sql.DB) (Etat, error) {
	var e Etat
	var cle string
	err := db.QueryRow(`SELECT adresse, cle, suspendue, motif_suspension, derniere_synchro, derniere_erreur, groupe
		FROM synchro_etat WHERE id = 1`).Scan(&e.Adresse, &cle, &e.Suspendue, &e.Motif, &e.DerniereSynchro, &e.DerniereErreur, &e.Groupe)
	if err != nil {
		return e, err
	}
	e.Liee = e.Adresse != "" && cle != ""
	if e.EnAttente, err = EnAttente(db); err != nil {
		return e, err
	}
	e.Sites, err = SitesPartages(db)
	return e, err
}

// NoterAbonnement garde l'état de l'abonnement envoyé par le serveur en
// ligne.
func NoterAbonnement(db *sql.DB, etat json.RawMessage) error {
	_, err := db.Exec(`UPDATE synchro_etat SET abonnement = ? WHERE id = 1`, string(etat))
	return err
}

// Abonnement renvoie le dernier état de l'abonnement reçu du serveur en
// ligne (vide : rien reçu encore).
func Abonnement(db *sql.DB) (json.RawMessage, error) {
	var s string
	err := db.QueryRow(`SELECT abonnement FROM synchro_etat WHERE id = 1`).Scan(&s)
	if errors.Is(err, sql.ErrNoRows) || s == "" {
		return nil, nil
	}
	return json.RawMessage(s), err
}

// Suspendue dit si kassMedical+ a suspendu la clinique, et pourquoi.
func Suspendue(db *sql.DB) (bool, string, error) {
	var s bool
	var motif string
	err := db.QueryRow(`SELECT suspendue, motif_suspension FROM synchro_etat WHERE id = 1`).Scan(&s, &motif)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", nil
	}
	return s, motif, err
}

// ErrCle signale une clé de liaison mal écrite.
var ErrCle = errors.New("clé de liaison invalide")

// CodeDeCle renvoie le code de clinique inscrit au début d'une clé de
// liaison (« <code>.<secret> » ou « <code>.<secret>.<empreinte> »).
func CodeDeCle(cle string) (string, bool) {
	cle, empreinte := SeparerCle(cle)
	code, secret, ok := strings.Cut(cle, ".")
	return code, ok && code != "" && len(secret) >= 20 && !strings.Contains(secret, ".") && (empreinte == "" || empreinteValide.MatchString(empreinte))
}

var empreinteValide = regexp.MustCompile(`^[0-9a-f]{32}$`)

// SeparerCle sépare la clé envoyée au serveur en ligne de l'empreinte de
// son certificat, ajoutée à la fin de la clé quand le serveur en ligne a
// fabriqué son propre certificat (il n'a pas encore de nom de domaine).
func SeparerCle(cle string) (cleServeur, empreinte string) {
	cle = strings.TrimSpace(cle)
	if strings.Count(cle, ".") >= 2 {
		i := strings.LastIndex(cle, ".")
		return cle[:i], strings.ToLower(cle[i+1:])
	}
	return cle, ""
}

// clientEpingle renvoie un client qui n'accepte que le certificat dont
// l'empreinte est dans la clé de liaison : personne d'autre ne peut se
// faire passer pour le serveur en ligne, même sans nom de domaine.
//
// Avec un nom de domaine (https://app.kassmedical.com, derrière IIS), le
// serveur montre un vrai certificat (Let's Encrypt) au lieu du certificat
// fait maison : il est alors accepté s'il passe la vérification habituelle
// (autorité reconnue, bon nom). Une adresse IP n'est jamais acceptée
// autrement que par l'empreinte.
func clientEpingle(base *http.Client, empreinte string) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if t, ok := base.Transport.(*http.Transport); ok {
		transport = t.Clone()
	}
	var racines *x509.CertPool
	if transport.TLSClientConfig != nil {
		racines = transport.TLSClientConfig.RootCAs
	}
	transport.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS12,
		// La vérification habituelle est faite à la main ci-dessous,
		// seulement quand l'empreinte ne correspond pas.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return ErrCertificat
			}
			if certificat.Empreinte(cs.PeerCertificates[0].Raw) == empreinte {
				return nil
			}
			if cs.ServerName == "" || net.ParseIP(cs.ServerName) != nil {
				return ErrCertificat
			}
			intermediaires := x509.NewCertPool()
			for _, c := range cs.PeerCertificates[1:] {
				intermediaires.AddCert(c)
			}
			if _, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{
				DNSName: cs.ServerName, Roots: racines, Intermediates: intermediaires,
			}); err != nil {
				return ErrCertificat
			}
			return nil
		},
	}
	c := *base
	c.Transport = transport
	return &c
}

// ErrCertificat signale un serveur en ligne dont le certificat n'est pas
// celui de la clé de liaison.
var ErrCertificat = errors.New("le serveur en ligne n'a pas le certificat attendu : vérifiez l'adresse, ou demandez une nouvelle clé de liaison")

// Lier enregistre l'adresse du serveur en ligne et la clé de liaison de
// la clinique. Tout sera envoyé au prochain passage.
func Lier(db *sql.DB, code, adresse, cle string) error {
	adresse = strings.TrimRight(strings.TrimSpace(adresse), "/")
	cle = strings.TrimSpace(cle)
	u, err := url.Parse(adresse)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("l'adresse du serveur en ligne doit commencer par https:// (ou http:// pour un essai)")
	}
	c, ok := CodeDeCle(cle)
	if !ok {
		return ErrCle
	}
	if _, empreinte := SeparerCle(cle); empreinte != "" && u.Scheme != "https" {
		return errors.New("cette clé de liaison va avec une adresse en https://")
	}
	if c != code {
		return fmt.Errorf("cette clé de liaison est celle de la clinique « %s », pas de « %s »", c, code)
	}
	_, err = db.Exec(`UPDATE synchro_etat SET adresse = ?, cle = ?, tout_envoyer = 1, derniere_erreur = '' WHERE id = 1`, adresse, cle)
	return err
}

// Delier arrête l'envoi des données de la clinique.
func Delier(db *sql.DB) error {
	_, err := db.Exec(`UPDATE synchro_etat SET adresse = '', cle = '', derniere_erreur = '' WHERE id = 1`)
	return err
}

// PaquetsMax est le nombre de paquets envoyés à chaque passage. Le reste
// part au passage suivant.
const PaquetsMax = 50

// Envoyer envoie au serveur en ligne tout ce qui attend dans le journal
// de la clinique (dans la limite de PaquetsMax paquets). Sans liaison,
// il ne fait rien.
func Envoyer(ctx context.Context, client *http.Client, db *sql.DB, code string, schema int) error {
	var adresse, cle string
	if err := db.QueryRow(`SELECT adresse, cle FROM synchro_etat WHERE id = 1`).Scan(&adresse, &cle); err != nil {
		return err
	}
	if adresse == "" || cle == "" {
		return nil
	}
	cle, empreinte := SeparerCle(cle)
	if empreinte != "" {
		client = clientEpingle(client, empreinte)
	}
	err := envoyerTout(ctx, client, db, code, schema, adresse, cle)
	message := ""
	if err != nil {
		message = err.Error()
	}
	if _, e := db.Exec(`UPDATE synchro_etat SET derniere_erreur = ? WHERE id = 1`, message); e != nil && err == nil {
		err = e
	}
	return err
}

func envoyerTout(ctx context.Context, client *http.Client, db *sql.DB, code string, schema int, adresse, cle string) error {
	if err := ToutNoter(db); err != nil {
		return err
	}
	for range PaquetsMax {
		p, err := PreparerPaquet(db, code, schema)
		if err != nil {
			return err
		}
		if !p.Vide() {
			n, err := EnAttente(db)
			if err != nil {
				return err
			}
			p.Paquet.EnAttente = n - len(p.Paquet.Lignes)
		}
		// Même vide, le paquet part : la réponse dit si la clinique est
		// suspendue, et le serveur en ligne sait qu'elle est à jour.
		rep, err := poster(ctx, client, adresse, cle, &p.Paquet)
		if err != nil {
			return err
		}
		if _, err := db.Exec(`UPDATE synchro_etat SET suspendue = ?, motif_suspension = ? WHERE id = 1`,
			rep.Suspendue, rep.Motif); err != nil {
			return err
		}
		if len(rep.Abonnement) > 0 {
			if err := NoterAbonnement(db, rep.Abonnement); err != nil {
				return err
			}
		}
		if p.Vide() {
			if _, err := db.Exec(`UPDATE synchro_etat SET derniere_synchro = ? WHERE id = 1`,
				time.Now().UTC().Format(time.RFC3339)); err != nil {
				return err
			}
			// Tout est parti : on reçoit les dossiers des autres sites
			// du groupe, s'il y en a.
			if rep.Suspendue {
				return nil
			}
			return recevoirGroupe(ctx, client, db, code, adresse, cle)
		}
		if err := p.Recue(db); err != nil {
			return err
		}
	}
	return nil
}

func poster(ctx context.Context, client *http.Client, adresse, cle string, p *Paquet) (*Reponse, error) {
	var corps bytes.Buffer
	gz := gzip.NewWriter(&corps)
	if err := json.NewEncoder(gz).Encode(p); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	ctx, annuler := context.WithTimeout(ctx, 2*time.Minute)
	defer annuler()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, adresse+"/api/synchro/envoi", &corps)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+cle)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	rep, err := client.Do(req)
	if errors.Is(err, ErrCertificat) {
		return nil, ErrCertificat
	}
	if err != nil {
		return nil, errors.New("serveur en ligne injoignable (pas d'internet ?)")
	}
	defer rep.Body.Close()
	brut, _ := io.ReadAll(io.LimitReader(rep.Body, 1<<20))
	if rep.StatusCode != http.StatusOK {
		var e struct {
			Erreur string `json:"erreur"`
		}
		if json.Unmarshal(brut, &e) == nil && e.Erreur != "" {
			return nil, errors.New(e.Erreur)
		}
		return nil, fmt.Errorf("le serveur en ligne répond %d", rep.StatusCode)
	}
	var r Reponse
	if err := json.Unmarshal(brut, &r); err != nil {
		return nil, fmt.Errorf("réponse illisible du serveur en ligne : %w", err)
	}
	return &r, nil
}

// LirePaquet lit le corps d'un envoi (côté serveur en ligne).
func LirePaquet(r *http.Request, max int64) (*Paquet, error) {
	var corps io.Reader = http.MaxBytesReader(nil, r.Body, max)
	if r.Header.Get("Content-Encoding") == "gzip" {
		gz, err := gzip.NewReader(corps)
		if err != nil {
			return nil, err
		}
		defer gz.Close()
		corps = io.LimitReader(gz, 8*max)
	}
	var p Paquet
	if err := json.NewDecoder(corps).Decode(&p); err != nil {
		return nil, err
	}
	return &p, nil
}
