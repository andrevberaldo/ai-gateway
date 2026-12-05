// Package netguard cria clientes HTTP que recusam endereços de rede privada,
// para evitar SSRF quando o gateway busca descritores e chama serviços.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

var ErrPrivateAddress = errors.New("endereço de rede privada bloqueado")

// IsBlocked diz se um IP deve ser recusado quando redes privadas não são permitidas.
func IsBlocked(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() ||
		ip.IsInterfaceLocalMulticast() ||
		// 100.64.0.0/10 (CGNAT) e o endpoint de metadados de nuvem ficam fora também.
		netip.MustParsePrefix("100.64.0.0/10").Contains(ip)
}

// Dialer devolve um dialer que valida o IP já resolvido, no momento da conexão.
func Dialer(allowPrivate bool) *net.Dialer {
	d := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	if allowPrivate {
		return d
	}
	d.Control = func(network, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip, err := netip.ParseAddr(host)
		if err != nil {
			return err
		}
		if IsBlocked(ip) {
			return fmt.Errorf("%w: %s", ErrPrivateAddress, ip)
		}
		return nil
	}
	return d
}

// Transport devolve um http.Transport com o dialer protegido.
func Transport(allowPrivate bool) *http.Transport {
	d := Dialer(allowPrivate)
	return &http.Transport{
		Proxy:                 nil, // tráfego para os serviços não passa por proxy de ambiente
		DialContext:           func(ctx context.Context, n, a string) (net.Conn, error) { return d.DialContext(ctx, n, a) },
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          200,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
	}
}

// Client devolve um http.Client protegido com timeout total.
func Client(allowPrivate bool, timeout time.Duration) *http.Client {
	return &http.Client{Transport: Transport(allowPrivate), Timeout: timeout}
}
