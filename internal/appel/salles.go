package appel

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"
)

// Message est un message de mise en relation entre les deux appareils
// (offre, réponse, état de l'appel). Il ne contient ni image ni son.
type Message struct {
	N       int             `json:"n"`
	De      string          `json:"de"` // medecin, patient
	Type    string          `json:"type"`
	Donnees json.RawMessage `json:"donnees,omitempty"`
}

// Types de messages acceptés.
var typesMessages = map[string]bool{
	"present": true, // un appareil vient d'ouvrir la page de l'appel
	"offre":   true, // description de l'appel (médecin)
	"reponse": true, // réponse à l'offre (patient)
	"voix":    true, // passage en voix seule, ou retour à la vidéo
	"fin":     true, // le médecin a raccroché
	"quitte":  true, // la page a été fermée
}

// Limites d'une salle : nombre de messages gardés et taille d'un message.
const (
	MessagesGardes   = 200
	TailleMaxMessage = 64 << 10
	SalleOubliee     = 6 * time.Hour
	// PresenceRecente : sans nouvelle depuis ce temps, l'autre appareil
	// n'est plus considéré comme connecté.
	PresenceRecente = 40 * time.Second
)

// ErrMessage : message refusé (type inconnu ou trop gros).
var ErrMessage = errors.New("message refusé")

type salle struct {
	messages []Message
	dernier  int
	vu       map[string]time.Time
	termine  bool
	reveil   chan struct{} // fermé à chaque nouveau message
	touche   time.Time
}

// salles garde en mémoire les appels en cours.
type salles struct {
	mu         sync.Mutex
	tout       map[string]*salle
	maintenant func() time.Time
}

func (ss *salles) obtenir(cle string) *salle {
	now := ss.maintenant()
	for k, x := range ss.tout {
		if now.Sub(x.touche) > SalleOubliee {
			delete(ss.tout, k)
		}
	}
	x := ss.tout[cle]
	if x == nil {
		x = &salle{vu: map[string]time.Time{}, reveil: make(chan struct{})}
		ss.tout[cle] = x
	}
	x.touche = now
	return x
}

// Poster ajoute un message à la salle et réveille l'autre appareil.
func (ss *salles) Poster(cle, de, typ string, donnees json.RawMessage) (int, error) {
	if !typesMessages[typ] || len(donnees) > TailleMaxMessage {
		return 0, ErrMessage
	}
	ss.mu.Lock()
	defer ss.mu.Unlock()
	x := ss.obtenir(cle)
	x.vu[de] = ss.maintenant()
	switch {
	case typ == "fin":
		x.termine = true
	case typ == "present" && de == Medecin, typ == "offre":
		x.termine = false // le médecin rappelle
	}
	x.dernier++
	x.messages = append(x.messages, Message{N: x.dernier, De: de, Type: typ, Donnees: donnees})
	if len(x.messages) > MessagesGardes {
		x.messages = x.messages[len(x.messages)-MessagesGardes:]
	}
	close(x.reveil)
	x.reveil = make(chan struct{})
	return x.dernier, nil
}

// Etat est ce qu'un appareil reçoit en attendant les messages.
type Etat struct {
	Messages      []Message `json:"messages"`
	Dernier       int       `json:"dernier"`
	AutreConnecte bool      `json:"autreConnecte"`
	Termine       bool      `json:"termine"`
}

// Attendre renvoie les messages de l'autre appareil arrivés après
// « apres », en attendant au plus « delai » qu'il y en ait. apres < 0
// donne seulement la position actuelle (page qui s'ouvre).
func (ss *salles) Attendre(ctx context.Context, cle, pour string, apres int, delai time.Duration) Etat {
	fin := time.NewTimer(delai)
	defer fin.Stop()
	for {
		ss.mu.Lock()
		x := ss.obtenir(cle)
		now := ss.maintenant()
		x.vu[pour] = now
		autre := Patient
		if pour == Patient {
			autre = Medecin
		}
		e := Etat{Messages: []Message{}, Dernier: x.dernier, Termine: x.termine,
			AutreConnecte: !x.vu[autre].IsZero() && now.Sub(x.vu[autre]) < PresenceRecente}
		if apres >= 0 {
			for _, m := range x.messages {
				if m.N > apres && m.De != pour {
					e.Messages = append(e.Messages, m)
				}
			}
		}
		reveil := x.reveil
		ss.mu.Unlock()
		if apres < 0 || len(e.Messages) > 0 {
			return e
		}
		select {
		case <-reveil:
		case <-fin.C:
			return e
		case <-ctx.Done():
			return e
		}
	}
}

// Quitter note qu'un appareil a fermé la page.
func (ss *salles) Quitter(cle, de string) {
	ss.mu.Lock()
	defer ss.mu.Unlock()
	if x := ss.tout[cle]; x != nil {
		delete(x.vu, de)
	}
}
