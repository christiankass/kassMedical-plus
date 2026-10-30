package paiement

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Client parle à pawaPay (API v2), l'agrégateur choisi par christian le
// 30/10/2026 : un seul contrat pour M-Pesa, Airtel Money, Orange Money,
// MTN… dans la plupart des pays de kassMedical+.
//
// Le paiement d'un patient est un « dépôt » : pawaPay envoie une demande
// sur son téléphone, il la valide avec son code secret, l'argent arrive
// sur le compte marchand de la clinique. On demande ensuite l'état du
// dépôt jusqu'à ce qu'il soit terminé (payé ou refusé).
type Client struct {
	Adresse string
	Jeton   string
	HTTP    *http.Client
}

// Adresses de pawaPay : l'essai gratuit (sandbox, aucun argent réel) et
// le vrai service. Variable pour que les essais automatiques la changent.
var Adresses = map[string]string{
	ModeEssai: "https://api.sandbox.pawapay.io",
	ModeReel:  "https://api.pawapay.io",
}

// ErrJetonRefuse : pawaPay ne reconnaît pas le jeton d'accès.
var ErrJetonRefuse = errors.New("jeton refusé par pawaPay")

// ErrInjoignable : pawaPay n'a pas pu être joint (pas d'internet ?).
var ErrInjoignable = errors.New("pawaPay injoignable")

// NouveauClient prépare un client pour le mode donné (essai ou réel).
func NouveauClient(mode, jeton string) *Client {
	return &Client{Adresse: Adresses[mode], Jeton: jeton, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

// Operateur est un opérateur de Mobile Money ouvert sur le compte.
type Operateur struct {
	Code     string   `json:"code"` // VODACOM_MPESA_COD…
	Nom      string   `json:"nom"`  // M-Pesa…
	Monnaies []string `json:"monnaies"`
}

// Configuration est ce que pawaPay dit du compte marchand.
type Configuration struct {
	Entreprise string      `json:"entreprise"`
	Operateurs []Operateur `json:"operateurs"`
}

// Configuration lit le compte : le nom de l'entreprise et les opérateurs
// ouverts pour les paiements dans le pays (code ISO à trois lettres).
// Elle sert aussi à vérifier le jeton.
func (c *Client) Configuration(ctx context.Context, pays3 string) (Configuration, error) {
	var rep struct {
		CompanyName string `json:"companyName"`
		Countries   []struct {
			Country   string `json:"country"`
			Providers []struct {
				Provider                string          `json:"provider"`
				DisplayName             string          `json:"displayName"`
				NameDisplayedToCustomer string          `json:"nameDisplayedToCustomer"`
				Currencies              json.RawMessage `json:"currencies"`
			} `json:"providers"`
		} `json:"countries"`
	}
	q := url.Values{"country": {pays3}, "operationType": {"DEPOSIT"}}
	if err := c.appel(ctx, http.MethodGet, "/v2/active-conf?"+q.Encode(), nil, &rep); err != nil {
		return Configuration{}, err
	}
	conf := Configuration{Entreprise: rep.CompanyName, Operateurs: []Operateur{}}
	for _, p := range rep.Countries {
		if p.Country != pays3 {
			continue
		}
		for _, o := range p.Providers {
			nom := o.DisplayName
			if nom == "" {
				nom = o.NameDisplayedToCustomer
			}
			if nom == "" {
				nom = o.Provider
			}
			conf.Operateurs = append(conf.Operateurs, Operateur{Code: o.Provider, Nom: nom, Monnaies: monnaies(o.Currencies)})
		}
	}
	return conf, nil
}

// monnaies lit la liste des monnaies d'un opérateur, donnée soit comme
// une liste d'objets {currency: …}, soit comme un objet indexé par la
// monnaie.
func monnaies(brut json.RawMessage) []string {
	l := []string{}
	var liste []struct {
		Currency string `json:"currency"`
	}
	if json.Unmarshal(brut, &liste) == nil {
		for _, m := range liste {
			if m.Currency != "" {
				l = append(l, m.Currency)
			}
		}
		return l
	}
	var objet map[string]json.RawMessage
	if json.Unmarshal(brut, &objet) == nil {
		for m := range objet {
			l = append(l, m)
		}
	}
	return l
}

// Prediction est l'opérateur d'un numéro, deviné par pawaPay.
type Prediction struct {
	Pays      string `json:"country"`
	Operateur string `json:"provider"`
	Telephone string `json:"phoneNumber"` // nettoyé : 243812345678
}

// ErrNumero : pawaPay ne reconnaît pas le numéro de téléphone.
var ErrNumero = errors.New("numéro non reconnu")

// Predire devine l'opérateur d'un numéro de téléphone.
func (c *Client) Predire(ctx context.Context, telephone string) (Prediction, error) {
	var p Prediction
	err := c.appel(ctx, http.MethodPost, "/v2/predict-provider", map[string]string{"phoneNumber": telephone}, &p)
	var e *ErreurPawaPay
	if errors.As(err, &e) && e.Statut == http.StatusBadRequest {
		return p, ErrNumero
	}
	if err == nil && p.Operateur == "" {
		return p, ErrNumero
	}
	return p, err
}

// Depot est une demande de paiement envoyée au téléphone d'un patient.
type Depot struct {
	Reference string // identifiant unique (UUID)
	Telephone string // nettoyé, avec l'indicatif, sans « + »
	Operateur string // VODACOM_MPESA_COD…
	Montant   int64
	Monnaie   string
	Message   string // ce que le patient lit sur son téléphone
}

// Etat d'un dépôt chez pawaPay.
type Etat struct {
	Statut       string // en_attente, paye, echoue
	Motif        string
	RefOperateur string
}

type raison struct {
	FailureCode    string `json:"failureCode"`
	FailureMessage string `json:"failureMessage"`
}

func (r *raison) texte() string {
	if r == nil {
		return ""
	}
	if r.FailureMessage != "" {
		return r.FailureMessage
	}
	return r.FailureCode
}

// Demander envoie la demande de paiement. Renvoyer la même référence ne
// fait jamais payer deux fois (pawaPay répond DUPLICATE_IGNORED).
func (c *Client) Demander(ctx context.Context, d Depot) (Etat, error) {
	corps := map[string]any{
		"depositId": d.Reference,
		"payer": map[string]any{
			"type":           "MMO",
			"accountDetails": map[string]string{"phoneNumber": d.Telephone, "provider": d.Operateur},
		},
		"amount":   fmt.Sprint(d.Montant),
		"currency": d.Monnaie,
	}
	if m := messageClient(d.Message); m != "" {
		corps["customerMessage"] = m
	}
	var rep struct {
		Status        string  `json:"status"`
		FailureReason *raison `json:"failureReason"`
	}
	if err := c.appel(ctx, http.MethodPost, "/v2/deposits", corps, &rep); err != nil {
		return Etat{}, err
	}
	switch rep.Status {
	case "ACCEPTED", "DUPLICATE_IGNORED":
		return Etat{Statut: StatutEnAttente}, nil
	default:
		return Etat{Statut: StatutEchoue, Motif: rep.FailureReason.texte()}, nil
	}
}

// Suivre demande où en est un dépôt.
func (c *Client) Suivre(ctx context.Context, reference string) (Etat, error) {
	var rep struct {
		Status string `json:"status"`
		Data   *struct {
			Status                string  `json:"status"`
			ProviderTransactionID string  `json:"providerTransactionId"`
			FailureReason         *raison `json:"failureReason"`
		} `json:"data"`
	}
	if err := c.appel(ctx, http.MethodGet, "/v2/deposits/"+url.PathEscape(reference), nil, &rep); err != nil {
		return Etat{}, err
	}
	if rep.Status != "FOUND" || rep.Data == nil {
		// Pas encore enregistré chez pawaPay : on attend encore.
		return Etat{Statut: StatutEnAttente}, nil
	}
	switch rep.Data.Status {
	case "COMPLETED":
		return Etat{Statut: StatutPaye, RefOperateur: rep.Data.ProviderTransactionID}, nil
	case "FAILED":
		return Etat{Statut: StatutEchoue, Motif: rep.Data.FailureReason.texte()}, nil
	default: // ACCEPTED, PROCESSING, IN_RECONCILIATION
		return Etat{Statut: StatutEnAttente}, nil
	}
}

// messageClient garde ce que pawaPay accepte dans le message montré au
// patient : lettres sans accents, chiffres et espaces, 4 à 22 caractères,
// coupé entre deux mots.
func messageClient(s string) string {
	var b strings.Builder
	for _, r := range s {
		if a, ok := sansAccent[r]; ok {
			r = a
		}
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	m := strings.Join(strings.Fields(b.String()), " ")
	if len(m) > 22 {
		m = m[:23]
		if i := strings.LastIndexByte(m, ' '); i > 0 {
			m = m[:i]
		} else {
			m = m[:22]
		}
	}
	if len(m) < 4 {
		return ""
	}
	return m
}

var sansAccent = map[rune]rune{
	'à': 'a', 'â': 'a', 'ä': 'a', 'é': 'e', 'è': 'e', 'ê': 'e', 'ë': 'e', 'î': 'i', 'ï': 'i',
	'ô': 'o', 'ö': 'o', 'ù': 'u', 'û': 'u', 'ü': 'u', 'ç': 'c', 'ÿ': 'y',
	'À': 'A', 'Â': 'A', 'É': 'E', 'È': 'E', 'Ê': 'E', 'Î': 'I', 'Ô': 'O', 'Ù': 'U', 'Û': 'U', 'Ç': 'C',
}

// ErreurPawaPay est une réponse d'erreur de pawaPay.
type ErreurPawaPay struct {
	Statut  int
	Message string
}

func (e *ErreurPawaPay) Error() string {
	return fmt.Sprintf("pawaPay a répondu %d : %s", e.Statut, e.Message)
}

func (c *Client) appel(ctx context.Context, methode, chemin string, corps, reponse any) error {
	var lecteur io.Reader
	if corps != nil {
		b, err := json.Marshal(corps)
		if err != nil {
			return err
		}
		lecteur = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, methode, strings.TrimRight(c.Adresse, "/")+chemin, lecteur)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.Jeton)
	req.Header.Set("Accept", "application/json")
	if corps != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rep, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w : %v", ErrInjoignable, err)
	}
	defer rep.Body.Close()
	brut, err := io.ReadAll(io.LimitReader(rep.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("%w : %v", ErrInjoignable, err)
	}
	if rep.StatusCode == http.StatusUnauthorized || rep.StatusCode == http.StatusForbidden {
		return ErrJetonRefuse
	}
	if rep.StatusCode < 200 || rep.StatusCode > 299 {
		var e struct {
			FailureReason *raison `json:"failureReason"`
			ErrorMessage  string  `json:"errorMessage"`
		}
		msg := strings.TrimSpace(string(brut))
		if json.Unmarshal(brut, &e) == nil {
			if t := e.FailureReason.texte(); t != "" {
				msg = t
			} else if e.ErrorMessage != "" {
				msg = e.ErrorMessage
			}
		}
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &ErreurPawaPay{Statut: rep.StatusCode, Message: msg}
	}
	if reponse == nil {
		return nil
	}
	if err := json.Unmarshal(brut, reponse); err != nil {
		return fmt.Errorf("réponse de pawaPay illisible : %w", err)
	}
	return nil
}

// nouvelleReference fabrique un identifiant unique (UUID version 4).
func nouvelleReference() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
