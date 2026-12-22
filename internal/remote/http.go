package remote

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

func URL(value string, base *url.URL) (*url.URL, error) {
	address, err := url.Parse(strings.TrimSpace(value))
	if err != nil || strings.TrimSpace(value) == "" {
		return nil, errors.New("expected an HTTP or HTTPS URL")
	}
	if base != nil {
		address = base.ResolveReference(address)
	}
	if address.Hostname() == "" || address.User != nil || address.Opaque != "" ||
		(address.Scheme != "http" && address.Scheme != "https") {
		return nil, errors.New("expected an HTTP or HTTPS URL without embedded credentials")
	}
	address.Fragment = ""
	return address, nil
}

var nonPublicRoutes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
}

func publicAddress(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() {
		return false
	}
	for _, prefix := range nonPublicRoutes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

// Client accepts public destinations. An explicitly configured origin may also
// use private addresses on its own host and port.
func Client(timeout time.Duration, trustedOrigin string) *http.Client {
	return client(timeout, trustedOrigin, false)
}

func client(timeout time.Duration, trustedOrigin string, stream bool) *http.Client {
	var trustedHost, trustedPort string
	if u, err := URL(trustedOrigin, nil); err == nil {
		trustedHost, trustedPort = u.Hostname(), u.Port()
		if trustedPort == "" {
			trustedPort = "80"
			if u.Scheme == "https" {
				trustedPort = "443"
			}
		}
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.ResponseHeaderTimeout = timeout
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	transport.DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		if trustedHost != "" && strings.EqualFold(host, trustedHost) && port == trustedPort {
			return dialer.DialContext(ctx, network, address)
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		var dialErr error
		for _, ip := range ips {
			if !publicAddress(ip) {
				continue
			}
			conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
			if err == nil {
				return conn, nil
			}
			dialErr = err
		}
		if dialErr != nil {
			return nil, dialErr
		}
		return nil, errors.New("remote source resolves to a local or restricted address")
	}
	if stream {
		timeout = 0
	}
	return &http.Client{Timeout: timeout, Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("too many remote redirects")
		}
		if _, err := URL(req.URL.String(), nil); err != nil {
			return err
		}
		if previous := via[len(via)-1]; previous.URL.Scheme == "https" && req.URL.Scheme != "https" {
			return errors.New("remote redirect downgraded HTTPS")
		}
		return nil
	}}
}

func ReadLimit(reader io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("remote response exceeds %d bytes", limit)
	}
	return data, nil
}

func CheckPublicHost(ctx context.Context, host string) error {
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return errors.New("could not resolve directory station hostname")
	}
	if len(ips) == 0 {
		return errors.New("directory station hostname has no addresses")
	}
	for _, address := range ips {
		if !publicAddress(address) {
			return errors.New("directory station hostname points to a local or restricted address")
		}
	}
	return nil
}
