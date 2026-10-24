package espacepatient

import (
	"strings"
	"testing"
)

func TestCode(t *testing.T) {
	vus := map[string]bool{}
	for i := 0; i < 200; i++ {
		c, err := nouveauCode()
		if err != nil {
			t.Fatal(err)
		}
		if len(c) != LongueurCode+1 || c[LongueurCode/2] != '-' {
			t.Fatalf("forme du code : %q", c)
		}
		for _, r := range strings.ReplaceAll(c, "-", "") {
			if !strings.ContainsRune(lettresCode, r) {
				t.Fatalf("lettre interdite dans %q", c)
			}
		}
		vus[c] = true
	}
	if len(vus) < 200 {
		t.Fatalf("codes répétés : %d différents sur 200", len(vus))
	}
	if n := normaliserCode(" k7m2-qx9p "); n != "K7M2QX9P" {
		t.Fatalf("normalisation : %q", n)
	}
}
