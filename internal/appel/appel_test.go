package appel

import (
	"context"
	"encoding/json"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/pion/turn/v4"
)

func TestJeton(t *testing.T) {
	s := NouveauAvecSecret([]byte("0123456789abcdef0123456789abcdef"))
	texte := s.Signer(Jeton{Clinique: "BB4827", RendezVous: 12, Role: Patient, Nom: "Joséphine Mbuyi", Autre: "Dr Tshibanda"})
	j, err := s.Lire(texte)
	if err != nil || j.Salle() != "BB4827/12" || j.Role != Patient || j.Autre != "Dr Tshibanda" {
		t.Fatalf("jeton relu : %v %+v", err, j)
	}
	// Changer une lettre des données : refusé.
	donnees, sig, _ := strings.Cut(texte, ".")
	faux := strings.Replace(donnees, donnees[5:6], "A", 1) + "." + sig
	if faux != texte {
		if _, err := s.Lire(faux); err != ErrJeton {
			t.Fatalf("jeton modifié accepté")
		}
	}
	// Autre clé de signature : refusé.
	autre := NouveauAvecSecret([]byte("ffffffffffffffffffffffffffffffff"))
	if _, err := autre.Lire(texte); err != ErrJeton {
		t.Fatal("jeton d'un autre serveur accepté")
	}
	// Périmé : refusé.
	s.maintenant = func() time.Time { return time.Now().Add(DureeJeton + time.Minute) }
	if _, err := s.Lire(texte); err != ErrJeton {
		t.Fatal("jeton périmé accepté")
	}
}

func TestSecretGarde(t *testing.T) {
	d := t.TempDir()
	a, err := Nouveau(d)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Nouveau(d)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Lire(a.Signer(Jeton{Clinique: "x", RendezVous: 1, Role: Medecin})); err != nil {
		t.Fatal("après un redémarrage, l'invitation doit rester valable")
	}
}

func TestSalle(t *testing.T) {
	s := NouveauAvecSecret([]byte("0123456789abcdef0123456789abcdef"))
	med := Jeton{Clinique: "c", RendezVous: 1, Role: Medecin}
	pat := Jeton{Clinique: "c", RendezVous: 1, Role: Patient}
	ctx := context.Background()

	// Le patient ouvre la page : position actuelle, rien à lire.
	e := s.Attendre(ctx, pat, -1, time.Second)
	if e.Dernier != 0 || e.AutreConnecte {
		t.Fatalf("salle vide : %+v", e)
	}
	// Le patient attend ; le médecin envoie son offre pendant ce temps.
	fini := make(chan Etat)
	go func() { fini <- s.Attendre(ctx, pat, 0, 5*time.Second) }()
	time.Sleep(50 * time.Millisecond)
	if _, err := s.Poster(med, "offre", json.RawMessage(`{"sdp":"v=0"}`)); err != nil {
		t.Fatal(err)
	}
	select {
	case e = <-fini:
	case <-time.After(2 * time.Second):
		t.Fatal("le patient n'a pas été réveillé")
	}
	if len(e.Messages) != 1 || e.Messages[0].Type != "offre" || !e.AutreConnecte {
		t.Fatalf("message reçu : %+v", e)
	}
	// Chacun ne reçoit que les messages de l'autre.
	if e := s.Attendre(ctx, med, 0, 10*time.Millisecond); len(e.Messages) != 0 {
		t.Fatalf("le médecin reçoit son propre message : %+v", e)
	}
	// Seul le médecin termine l'appel ; un type inconnu est refusé.
	if _, err := s.Poster(pat, "fin", nil); err != ErrMessage {
		t.Fatal("le patient ne termine pas l'appel")
	}
	if _, err := s.Poster(pat, "nimporte", nil); err != ErrMessage {
		t.Fatal("type inconnu accepté")
	}
	if _, err := s.Poster(med, "fin", nil); err != nil {
		t.Fatal(err)
	}
	if e := s.Attendre(ctx, pat, 1, 10*time.Millisecond); !e.Termine {
		t.Fatalf("appel terminé : %+v", e)
	}
	// Une autre salle ne voit rien.
	if e := s.Attendre(ctx, Jeton{Clinique: "c", RendezVous: 2, Role: Patient}, 0, 10*time.Millisecond); e.Dernier != 0 {
		t.Fatalf("salles mélangées : %+v", e)
	}
}

// TestRelais réserve un relais avec le mot de passe donné aux appareils.
func TestRelais(t *testing.T) {
	s := NouveauAvecSecret([]byte("0123456789abcdef0123456789abcdef"))
	l, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.LocalAddr().(*net.UDPAddr).Port
	l.Close()
	if err := s.DemarrerRelais(port, "127.0.0.1"); err != nil {
		t.Skipf("relais impossible ici : %v", err)
	}
	defer s.Arreter()
	ice := s.ServeursICE(Jeton{Clinique: "c", RendezVous: 1, Role: Patient}, "127.0.0.1")
	if len(ice) != 2 || ice[1].Username == "" {
		t.Fatalf("serveurs ICE : %+v", ice)
	}
	essai := func(motDePasse string) error {
		conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		c, err := turn.NewClient(&turn.ClientConfig{STUNServerAddr: "127.0.0.1:" + itoa(int64(port)),
			TURNServerAddr: "127.0.0.1:" + itoa(int64(port)), Conn: conn, Username: ice[1].Username, Password: motDePasse,
			Realm: royaumeRelais})
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		if err := c.Listen(); err != nil {
			t.Fatal(err)
		}
		r, err := c.Allocate()
		if err == nil {
			r.Close()
		}
		return err
	}
	if err := essai(ice[1].Credential); err != nil {
		t.Fatalf("relais refusé avec le bon mot de passe : %v", err)
	}
	if err := essai("faux"); err == nil {
		t.Fatal("relais accepté avec un faux mot de passe")
	}
	if autoriserPair(nil, net.ParseIP("127.0.0.1")) || autoriserPair(nil, net.ParseIP("192.168.1.10")) ||
		!autoriserPair(nil, net.ParseIP("41.243.10.20")) {
		t.Fatal("filtre des adresses relayées")
	}
}
