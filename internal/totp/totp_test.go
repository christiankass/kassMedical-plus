package totp

import (
	"encoding/base32"
	"testing"
	"time"
)

// Vecteurs de la RFC 6238 (SHA-1), ramenés à 6 chiffres.
func TestRFC6238(t *testing.T) {
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte("12345678901234567890"))
	for _, c := range []struct {
		t    int64
		code string
	}{{59, "287082"}, {1111111109, "081804"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		got, err := Code(secret, time.Unix(c.t, 0))
		if err != nil || got != c.code {
			t.Errorf("t=%d : %s, %v ; attendu %s", c.t, got, err, c.code)
		}
	}
}

func TestVerifier(t *testing.T) {
	s, err := NouveauSecret()
	if err != nil {
		t.Fatal(err)
	}
	maint := time.Unix(1_800_000_000, 0)
	c, _ := Code(s, maint)
	pas, ok := Verifier(s, c, maint, 0)
	if !ok {
		t.Fatal("code valable refusé")
	}
	if _, ok := Verifier(s, c, maint, pas); ok {
		t.Error("le même code accepté deux fois")
	}
	avant, _ := Code(s, maint.Add(-Pas))
	if _, ok := Verifier(s, avant, maint, 0); !ok {
		t.Error("code d'un pas en retard refusé")
	}
	vieux, _ := Code(s, maint.Add(-3*Pas))
	if _, ok := Verifier(s, vieux, maint, 0); ok && vieux != c {
		t.Error("code trop vieux accepté")
	}
	if _, ok := Verifier(s, "12345", maint, 0); ok {
		t.Error("code de 5 chiffres accepté")
	}
}
