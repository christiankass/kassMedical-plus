package certificat

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"testing"
)

func TestMaisonEstGarde(t *testing.T) {
	dir := t.TempDir()
	_, e1, err := Maison(dir)
	if err != nil || len(e1) != 32 {
		t.Fatalf("%q %v", e1, err)
	}
	_, e2, err := Maison(dir)
	if err != nil || e2 != e1 {
		t.Fatalf("le certificat a changé : %q %q %v", e1, e2, err)
	}
}

func TestHTTPVersHTTPS(t *testing.T) {
	cert, _, err := Maison(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			t.Error("requête sans TLS")
		}
		w.Write([]byte("bonjour"))
	})}
	go srv.Serve(Ecouter(l, &tls.Config{Certificates: []tls.Certificate{cert}}))
	defer srv.Close()
	adresse := l.Addr().String()

	sansSuivre := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := sansSuivre.Get("http://" + adresse + "/admin?x=1")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusMovedPermanently || r.Header.Get("Location") != "https://"+adresse+"/admin?x=1" {
		t.Fatalf("redirection : %d %q", r.StatusCode, r.Header.Get("Location"))
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}
	r, err = client.Get("https://" + adresse + "/")
	if err != nil {
		t.Fatal(err)
	}
	corps, _ := io.ReadAll(r.Body)
	r.Body.Close()
	if string(corps) != "bonjour" {
		t.Fatalf("https : %q", corps)
	}
}
