// Package certificat donne au serveur en ligne de kassMedical+ son
// certificat HTTPS.
//
// Tant que le serveur n'a pas de nom de domaine (on l'atteint par son
// adresse IP), aucune autorité ne peut signer son certificat : il en
// fabrique un lui-même au premier démarrage et le garde. Les cliniques le
// reconnaissent à son empreinte, inscrite dans leur clé de liaison ; le
// navigateur de l'administrateur affiche un avertissement qu'il faut
// accepter une fois.
//
// Avec un nom de domaine, on donne au serveur un vrai certificat (fichiers
// .pem) : il n'y a alors plus d'empreinte à vérifier.
package certificat

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

// Fichiers du certificat fabriqué, dans le dossier des données.
const (
	Dossier     = "certificat"
	FichierCert = "certificat.pem"
	FichierCle  = "cle-privee.pem"
)

// Empreinte renvoie l'empreinte courte d'un certificat (32 caractères
// hexadécimaux : la moitié de son SHA-256), celle des clés de liaison.
func Empreinte(der []byte) string {
	h := sha256.Sum256(der)
	return hex.EncodeToString(h[:16])
}

// Maison renvoie le certificat fabriqué par le serveur et son empreinte,
// en le créant au premier appel dans donnees/certificat.
func Maison(donnees string) (tls.Certificate, string, error) {
	dossier := filepath.Join(donnees, Dossier)
	cert, cle := filepath.Join(dossier, FichierCert), filepath.Join(dossier, FichierCle)
	if _, err := os.Stat(cert); errors.Is(err, os.ErrNotExist) {
		if err := fabriquer(dossier, cert, cle); err != nil {
			return tls.Certificate{}, "", err
		}
	}
	c, err := tls.LoadX509KeyPair(cert, cle)
	if err != nil {
		return tls.Certificate{}, "", err
	}
	return c, Empreinte(c.Certificate[0]), nil
}

// Fichiers charge un vrai certificat (nom de domaine) : pas d'empreinte.
func Fichiers(cert, cle string) (tls.Certificate, error) {
	return tls.LoadX509KeyPair(cert, cle)
}

func fabriquer(dossier, cert, cle string) error {
	if err := os.MkdirAll(dossier, 0o700); err != nil {
		return err
	}
	prive, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serie, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		return err
	}
	modele := &x509.Certificate{
		SerialNumber:          serie,
		Subject:               pkix.Name{CommonName: "kassMedical+ en ligne", Organization: []string{"kassMedical+"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(20, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              []string{"localhost"},
		IPAddresses:           adressesIP(),
	}
	der, err := x509.CreateCertificate(rand.Reader, modele, modele, &prive.PublicKey, prive)
	if err != nil {
		return err
	}
	clePKCS8, err := x509.MarshalPKCS8PrivateKey(prive)
	if err != nil {
		return err
	}
	if err := os.WriteFile(cle, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: clePKCS8}), 0o600); err != nil {
		return err
	}
	return os.WriteFile(cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

// adressesIP sont les adresses de l'ordinateur, inscrites dans le
// certificat (cela n'enlève pas l'avertissement du navigateur, mais
// permet de voir pour quelle adresse il a été fait).
func adressesIP() []net.IP {
	ips := []net.IP{net.IPv4(127, 0, 0, 1)}
	adresses, _ := net.InterfaceAddrs()
	for _, a := range adresses {
		if n, ok := a.(*net.IPNet); ok && !n.IP.IsLoopback() && !n.IP.IsLinkLocalUnicast() {
			ips = append(ips, n.IP)
		}
	}
	return ips
}
