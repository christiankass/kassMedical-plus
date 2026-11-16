package appel

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/pion/turn/v4"
)

// Ports du relais, à ouvrir dans le pare-feu du serveur en ligne :
// PortRelais en UDP et TCP, puis la plage de ports des appels en UDP.
const (
	PortRelais    = 3478
	PremierPort   = 49160
	DernierPort   = 49259
	royaumeRelais = "kassmedical"
)

// Service gère les appels du serveur en ligne.
type Service struct {
	secret     []byte
	salles     *salles
	maintenant func() time.Time
	relais     *turn.Server
	portRelais int
}

// Nouveau prépare le service des appels. dossier est celui des données
// du serveur en ligne (pour la clé de signature des invitations).
func Nouveau(dossier string) (*Service, error) {
	secret, err := chargerSecret(dossier)
	if err != nil {
		return nil, fmt.Errorf("clé des appels : %w", err)
	}
	return NouveauAvecSecret(secret), nil
}

// NouveauAvecSecret sert aux tests.
func NouveauAvecSecret(secret []byte) *Service {
	return &Service{secret: secret, salles: &salles{tout: map[string]*salle{}, maintenant: time.Now}, maintenant: time.Now}
}

// Poster, Attendre et Quitter : voir salles.
func (s *Service) Poster(j Jeton, typ string, donnees json.RawMessage) (int, error) {
	if typ == "fin" && j.Role != Medecin {
		return 0, ErrMessage // seul le médecin termine l'appel
	}
	return s.salles.Poster(j.Salle(), j.Role, typ, donnees)
}

func (s *Service) Attendre(ctx context.Context, j Jeton, apres int, delai time.Duration) Etat {
	return s.salles.Attendre(ctx, j.Salle(), j.Role, apres, delai)
}

func (s *Service) Quitter(j Jeton) { s.salles.Quitter(j.Salle(), j.Role) }

// ---------- Relais (TURN) ----------

// ServeurICE est un serveur que le navigateur utilise pour établir l'appel.
type ServeurICE struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// ServeursICE renvoie l'adresse du relais pour cet appareil, avec un mot
// de passe valable le temps de l'appel. hote est le nom (ou l'adresse IP)
// par lequel l'appareil joint le serveur en ligne.
func (s *Service) ServeursICE(j Jeton, hote string) []ServeurICE {
	if s.relais == nil || hote == "" {
		return []ServeurICE{}
	}
	if strings.Contains(hote, ":") && !strings.HasPrefix(hote, "[") {
		hote = "[" + hote + "]" // IPv6
	}
	p := strconv.Itoa(s.portRelais)
	nom := strconv.FormatInt(s.maintenant().Add(DureeJeton).Unix(), 10) + ":" + j.Clinique
	return []ServeurICE{
		{URLs: []string{"stun:" + hote + ":" + p}},
		{URLs: []string{"turn:" + hote + ":" + p + "?transport=udp", "turn:" + hote + ":" + p + "?transport=tcp"},
			Username: nom, Credential: s.motDePasseRelais(nom)},
	}
}

// motDePasseRelais suit la règle habituelle des relais TURN : le nom
// contient l'heure de fin, le mot de passe est sa signature.
func (s *Service) motDePasseRelais(nom string) string {
	m := hmac.New(sha1.New, s.secret)
	m.Write([]byte(nom))
	return base64.StdEncoding.EncodeToString(m.Sum(nil))
}

func (s *Service) authentifierRelais(nom, royaume string, _ net.Addr) ([]byte, bool) {
	fin, _, ok := strings.Cut(nom, ":")
	if !ok {
		return nil, false
	}
	t, err := strconv.ParseInt(fin, 10, 64)
	if err != nil || t < s.maintenant().Unix() {
		return nil, false
	}
	return turn.GenerateAuthKey(nom, royaume, s.motDePasseRelais(nom)), true
}

// autoriserPair refuse de relayer vers le serveur lui-même ou vers un
// réseau privé : le relais ne sert qu'à joindre l'appareil de l'autre
// personne, sur internet.
func autoriserPair(_ net.Addr, ip net.IP) bool {
	return !(ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast())
}

// DemarrerRelais lance le relais sur ce port (UDP et TCP). adresse est
// l'adresse IP publique du serveur ; vide, elle est cherchée parmi les
// cartes réseau (sur un VPS, l'adresse publique y est).
func (s *Service) DemarrerRelais(port int, adresse string) error {
	var ip net.IP
	if adresse != "" {
		ip = net.ParseIP(adresse)
		if ip == nil {
			return fmt.Errorf("adresse publique invalide : %q", adresse)
		}
	} else if ip = AdressePublique(); ip == nil {
		return fmt.Errorf("adresse IP publique introuvable : précisez-la avec -adresse-publique")
	}
	udp, err := net.ListenPacket("udp4", "0.0.0.0:"+strconv.Itoa(port))
	if err != nil {
		return fmt.Errorf("port %d (UDP) : %w", port, err)
	}
	tcp, err := net.Listen("tcp4", "0.0.0.0:"+strconv.Itoa(port))
	if err != nil {
		udp.Close()
		return fmt.Errorf("port %d (TCP) : %w", port, err)
	}
	generateur := func() turn.RelayAddressGenerator {
		return &turn.RelayAddressGeneratorPortRange{RelayAddress: ip, Address: "0.0.0.0", MinPort: PremierPort, MaxPort: DernierPort}
	}
	srv, err := turn.NewServer(turn.ServerConfig{
		Realm:       royaumeRelais,
		AuthHandler: s.authentifierRelais,
		PacketConnConfigs: []turn.PacketConnConfig{
			{PacketConn: udp, RelayAddressGenerator: generateur(), PermissionHandler: autoriserPair}},
		ListenerConfigs: []turn.ListenerConfig{
			{Listener: tcp, RelayAddressGenerator: generateur(), PermissionHandler: autoriserPair}},
	})
	if err != nil {
		udp.Close()
		tcp.Close()
		return err
	}
	s.relais, s.portRelais = srv, port
	log.Printf("relais des appels de téléconsultation : port %d (UDP et TCP), adresse %s, ports %d à %d (UDP)",
		port, ip, PremierPort, DernierPort)
	return nil
}

// AdressePublique renvoie la première adresse IPv4 publique des cartes
// réseau de l'ordinateur, ou nil.
func AdressePublique() net.IP {
	adresses, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	for _, a := range adresses {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := n.IP.To4()
		if ip != nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !(ip[0] == 100 && ip[1]&0xc0 == 64) {
			return ip
		}
	}
	return nil
}

// Arreter ferme le relais.
func (s *Service) Arreter() {
	if s.relais != nil {
		s.relais.Close()
	}
}
