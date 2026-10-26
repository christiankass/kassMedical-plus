package synchro

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/christiankass/kassmedical-plus/internal/certificat"
)

// Le certificat d'essai de httptest est valable pour « example.com » et
// 127.0.0.1 ; le client d'essai le reconnaît comme une vraie autorité.
func TestCertificatAccepte(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()
	adresse := srv.Listener.Addr().String()
	vers := func(nom string) string { return "https://" + nom + "/" }

	cas := []struct {
		nom, url, empreinte string
		ok                  bool
	}{
		{"bonne empreinte, adresse IP", vers(adresse), empreinteDe(t, srv), true},
		{"autre empreinte, adresse IP", vers(adresse), strings.Repeat("0", 32), false},
		{"autre empreinte, nom de domaine reconnu", vers("example.com"), strings.Repeat("0", 32), true},
		{"autre empreinte, mauvais nom", vers("kassmedical.invalid"), strings.Repeat("0", 32), false},
	}
	for _, c := range cas {
		base := srv.Client()
		tr := base.Transport.(*http.Transport).Clone()
		tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, adresse)
		}
		base.Transport = tr
		rep, err := clientEpingle(base, c.empreinte).Get(c.url)
		if err == nil {
			rep.Body.Close()
		}
		if c.ok && err != nil {
			t.Errorf("%s : refusé (%v)", c.nom, err)
		}
		if !c.ok && (err == nil || !errors.Is(err, ErrCertificat)) {
			t.Errorf("%s : %v, attendu un refus du certificat", c.nom, err)
		}
	}

	// Sans l'autorité d'essai (racines du système), le certificat de
	// httptest n'est pas reconnu même pour example.com.
	nu := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, adresse)
	}}}
	if _, err := clientEpingle(nu, strings.Repeat("0", 32)).Get(vers("example.com")); !errors.Is(err, ErrCertificat) {
		t.Errorf("autorité inconnue : %v", err)
	}
}

func empreinteDe(t *testing.T, srv *httptest.Server) string {
	t.Helper()
	return certificat.Empreinte(srv.Certificate().Raw)
}
