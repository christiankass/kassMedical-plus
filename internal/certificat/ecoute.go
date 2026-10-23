package certificat

import (
	"bufio"
	"crypto/tls"
	"net"
	"net/http"
	"sync"
	"time"
)

// Ecouter renvoie un listener HTTPS qui accepte aussi, sur le même port,
// une adresse tapée en http:// : le navigateur est renvoyé vers
// https:// au lieu de recevoir « Client sent an HTTP request to an HTTPS
// server ». Les connexions acceptées sont déjà des *tls.Conn.
func Ecouter(l net.Listener, conf *tls.Config) net.Listener {
	e := &ecoute{Listener: l, conf: conf, prets: make(chan net.Conn), fin: make(chan struct{})}
	go e.trier()
	return e
}

type ecoute struct {
	net.Listener
	conf   *tls.Config
	prets  chan net.Conn
	erreur error
	fin    chan struct{}
	une    sync.Once
}

func (e *ecoute) trier() {
	for {
		c, err := e.Listener.Accept()
		if err != nil {
			e.erreur = err
			e.une.Do(func() { close(e.fin) })
			return
		}
		go e.aiguiller(c)
	}
}

// aiguiller regarde le premier octet : 0x16 ouvre une poignée de main TLS,
// le reste est du HTTP en clair.
func (e *ecoute) aiguiller(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	lecteur := bufio.NewReader(c)
	premier, err := lecteur.Peek(1)
	if err != nil {
		c.Close()
		return
	}
	c.SetReadDeadline(time.Time{})
	if premier[0] != 0x16 {
		rediriger(c, lecteur)
		return
	}
	select {
	case e.prets <- tls.Server(&connLue{Conn: c, lecteur: lecteur}, e.conf):
	case <-e.fin:
		c.Close()
	}
}

func rediriger(c net.Conn, lecteur *bufio.Reader) {
	defer c.Close()
	r, err := http.ReadRequest(lecteur)
	if err != nil || r.Host == "" {
		return
	}
	c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	c.Write([]byte("HTTP/1.1 301 Moved Permanently\r\nLocation: https://" + r.Host + r.URL.RequestURI() +
		"\r\nConnection: close\r\nContent-Length: 0\r\n\r\n"))
}

func (e *ecoute) Accept() (net.Conn, error) {
	select {
	case c := <-e.prets:
		return c, nil
	case <-e.fin:
		return nil, e.erreur
	}
}

// connLue rend d'abord les octets déjà lus pour regarder le premier.
type connLue struct {
	net.Conn
	lecteur *bufio.Reader
}

func (c *connLue) Read(b []byte) (int, error) { return c.lecteur.Read(b) }
