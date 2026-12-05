package netguard

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestIsBlocked(t *testing.T) {
	for ip, want := range map[string]bool{
		"127.0.0.1": true, "10.1.2.3": true, "192.168.0.10": true, "172.16.5.5": true,
		"169.254.169.254": true, "100.64.1.1": true, "::1": true, "fd00::1": true, "0.0.0.0": true,
		"::ffff:127.0.0.1": true,
		"8.8.8.8":          false, "1.1.1.1": false, "2606:4700::1111": false,
	} {
		if got := IsBlocked(netip.MustParseAddr(ip)); got != want {
			t.Errorf("IsBlocked(%s) = %v, esperado %v", ip, got, want)
		}
	}
}

func TestClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	_, err := Client(false, 2*time.Second).Get(srv.URL)
	if !errors.Is(err, ErrPrivateAddress) {
		t.Fatalf("esperava bloqueio, veio %v", err)
	}
	resp, err := Client(true, 2*time.Second).Get(srv.URL)
	if err != nil {
		t.Fatalf("com redes privadas liberadas: %v", err)
	}
	resp.Body.Close()
}
