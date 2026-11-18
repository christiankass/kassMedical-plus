// Package relais fait passer les demandes d'un médecin connecté au
// serveur en ligne jusqu'au serveur de sa clinique, puis rapporte la
// réponse.
//
// Le serveur en ligne n'a qu'une copie des données : rien n'y est écrit.
// Le serveur de la clinique, derrière sa box, ne peut pas être appelé
// depuis internet ; c'est donc lui qui vient chercher les demandes (il
// attend chez le serveur en ligne qu'il y en ait une), les fait lui-même
// comme si le médecin était dans la clinique, et renvoie la réponse.
package relais

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// Demande est une requête du médecin, recopiée telle quelle.
type Demande struct {
	ID            string `json:"id"`
	UtilisateurID int64  `json:"utilisateurId"`
	Methode       string `json:"methode"`
	Chemin        string `json:"chemin"`
	Requete       string `json:"requete"` // ce qui suit « ? » dans l'adresse
	Corps         []byte `json:"corps"`
	IP            string `json:"ip"`
}

// Reponse est ce que le serveur de la clinique a répondu.
type Reponse struct {
	ID     string `json:"id"`
	Statut int    `json:"statut"`
	Type   string `json:"type"`
	Corps  []byte `json:"corps"`
}

// Délais.
var (
	// DelaiPrise : le serveur de la clinique doit prendre la demande dans
	// ce délai, sinon il est tenu pour injoignable.
	DelaiPrise = 12 * time.Second
	// DelaiReponse : une fois prise, la réponse doit arriver dans ce délai.
	DelaiReponse = 45 * time.Second
	// Presence : depuis son dernier passage, la clinique est dite
	// joignable pendant ce temps.
	Presence = 45 * time.Second
)

// Erreurs renvoyées au médecin.
var (
	ErrInjoignable = errors.New("le serveur de la clinique ne répond pas")
	ErrDelai       = errors.New("le serveur de la clinique a mis trop de temps à répondre")
)

type attente struct {
	demande Demande
	prise   chan struct{}
	reponse chan Reponse
}

type file struct {
	attentes []*attente          // pas encore prises
	enCours  map[string]*attente // prises, réponse attendue
	reveil   chan struct{}       // fermé à l'arrivée d'une demande
	vuLe     time.Time
}

// Files garde, en mémoire, une file par clinique.
type Files struct {
	mu    sync.Mutex
	files map[string]*file
	Maxi  int // demandes en attente au plus par clinique
}

// Nouveau renvoie des files vides.
func Nouveau() *Files { return &Files{files: map[string]*file{}, Maxi: 50} }

func (f *Files) fileDe(code string) *file {
	x := f.files[code]
	if x == nil {
		x = &file{enCours: map[string]*attente{}, reveil: make(chan struct{})}
		f.files[code] = x
	}
	return x
}

func identifiant() string {
	var b [12]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Joignable dit si le serveur de la clinique est passé il y a peu.
func (f *Files) Joignable(code string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	x := f.files[code]
	return x != nil && time.Since(x.vuLe) < Presence
}

// Envoyer place la demande dans la file de la clinique et attend sa
// réponse.
func (f *Files) Envoyer(ctx context.Context, code string, d Demande) (Reponse, error) {
	d.ID = identifiant()
	a := &attente{demande: d, prise: make(chan struct{}), reponse: make(chan Reponse, 1)}
	f.mu.Lock()
	x := f.fileDe(code)
	if len(x.attentes) >= f.Maxi {
		f.mu.Unlock()
		return Reponse{}, ErrInjoignable
	}
	x.attentes = append(x.attentes, a)
	close(x.reveil)
	x.reveil = make(chan struct{})
	f.mu.Unlock()

	retirer := func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		for i, b := range x.attentes {
			if b == a {
				x.attentes = append(x.attentes[:i], x.attentes[i+1:]...)
				break
			}
		}
		delete(x.enCours, d.ID)
	}
	select {
	case <-a.prise:
	case <-time.After(DelaiPrise):
		retirer()
		// Prise juste à ce moment-là ? On attend quand même sa réponse.
		select {
		case <-a.prise:
		default:
			return Reponse{}, ErrInjoignable
		}
	case <-ctx.Done():
		retirer()
		return Reponse{}, ctx.Err()
	}
	select {
	case r := <-a.reponse:
		return r, nil
	case <-time.After(DelaiReponse):
		retirer()
		return Reponse{}, ErrDelai
	case <-ctx.Done():
		retirer()
		return Reponse{}, ctx.Err()
	}
}

// Prendre (appelé pour le serveur de la clinique) renvoie les demandes en
// attente, en attendant jusqu'à attente qu'il en arrive une.
func (f *Files) Prendre(ctx context.Context, code string, attente time.Duration) []Demande {
	fin := time.After(attente)
	for {
		f.mu.Lock()
		x := f.fileDe(code)
		x.vuLe = time.Now()
		if len(x.attentes) > 0 {
			liste := make([]Demande, 0, len(x.attentes))
			for _, a := range x.attentes {
				liste = append(liste, a.demande)
				x.enCours[a.demande.ID] = a
				close(a.prise)
			}
			x.attentes = nil
			f.mu.Unlock()
			return liste
		}
		reveil := x.reveil
		f.mu.Unlock()
		select {
		case <-reveil:
		case <-fin:
			f.mu.Lock()
			f.fileDe(code).vuLe = time.Now()
			f.mu.Unlock()
			return nil
		case <-ctx.Done():
			return nil
		}
	}
}

// Repondre transmet la réponse du serveur de la clinique au médecin qui
// l'attend. Une réponse arrivée trop tard est ignorée.
func (f *Files) Repondre(code string, r Reponse) bool {
	f.mu.Lock()
	x := f.fileDe(code)
	a := x.enCours[r.ID]
	delete(x.enCours, r.ID)
	x.vuLe = time.Now()
	f.mu.Unlock()
	if a == nil {
		return false
	}
	a.reponse <- r
	return true
}
