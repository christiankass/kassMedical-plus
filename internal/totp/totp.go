// Package totp calcule les codes à 6 chiffres qui changent toutes les
// 30 secondes (RFC 6238), ceux qu'affichent Google Authenticator,
// Microsoft Authenticator et les autres applis du même genre.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// Pas est la durée de vie d'un code.
const Pas = 30 * time.Second

var encodage = base32.StdEncoding.WithPadding(base32.NoPadding)

// NouveauSecret tire un secret de 160 bits, écrit en base32 comme
// l'attendent les applis.
func NouveauSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return encodage.EncodeToString(b), nil
}

// Lien donne l'adresse otpauth:// à mettre dans le code QR.
func Lien(secret, emetteur, compte string) string {
	v := url.Values{}
	v.Set("secret", secret)
	v.Set("issuer", emetteur)
	return "otpauth://totp/" + url.PathEscape(emetteur+":"+compte) + "?" + v.Encode()
}

// code calcule le code du pas n.
func code(cle []byte, n int64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(n))
	h := hmac.New(sha1.New, cle)
	h.Write(msg[:])
	s := h.Sum(nil)
	o := s[len(s)-1] & 0x0f
	v := binary.BigEndian.Uint32(s[o:o+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// Code donne le code valable à l'instant t (pour les essais).
func Code(secret string, t time.Time) (string, error) {
	cle, err := encodage.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", err
	}
	return code(cle, t.Unix()/int64(Pas/time.Second)), nil
}

// Verifier contrôle le code saisi à l'instant t. Un pas d'avance ou de
// retard est accepté, pour une horloge de téléphone un peu décalée.
// Il rend le pas reconnu : un code déjà utilisé (pas <= dernierPas) est
// refusé, pour qu'un code vu par-dessus l'épaule ne serve pas deux fois.
func Verifier(secret, saisi string, t time.Time, dernierPas int64) (int64, bool) {
	saisi = strings.ReplaceAll(strings.TrimSpace(saisi), " ", "")
	if len(saisi) != 6 {
		return 0, false
	}
	cle, err := encodage.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return 0, false
	}
	n := t.Unix() / int64(Pas/time.Second)
	for _, d := range []int64{0, -1, 1} {
		p := n + d
		if p <= dernierPas {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(code(cle, p)), []byte(saisi)) == 1 {
			return p, true
		}
	}
	return 0, false
}
