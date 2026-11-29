package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

const maxLinkURL = 4096
const maxLinkHTML = 4 << 20

var errPublicURL = errors.New("destination must be a public HTTP(S) website")

// IsGlobalUnicast also includes several special-purpose ranges.
var nonPublicNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
}

var globalIPv6 = netip.MustParsePrefix("2000::/3")

func publicAddress(ip netip.Addr) bool {
	if ip.Zone() != "" {
		return false
	}
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || (ip.Is6() && !globalIPv6.Contains(ip)) {
		return false
	}
	for _, network := range nonPublicNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

func validateRecipeURL(u *url.URL) error {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || len(u.String()) > maxLinkURL {
		return errPublicURL
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		if publicAddress(ip) {
			return nil
		}
		return errPublicURL
	}
	if !strings.Contains(host, ".") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".home.arpa") || strings.ContainsAny(host, "%:") {
		return errPublicURL
	}
	return nil
}

func resolvePublicHost(ctx context.Context, host string) ([]netip.Addr, error) {
	// Qualify DNS names to avoid resolving them through a local search domain.
	if _, err := netip.ParseAddr(host); err != nil {
		host = strings.TrimSuffix(host, ".") + "."
	}
	addresses, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, errPublicURL
	}
	for _, address := range addresses {
		if !publicAddress(address) {
			return nil, errPublicURL
		}
	}
	return addresses, nil
}

func dialRecipeHost(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	addresses, err := resolvePublicHost(ctx, host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 3 * time.Second}
	for _, ip := range addresses {
		// Dial the checked address directly so DNS cannot change it after validation.
		var conn net.Conn
		conn, err = dialer.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, err
}

func checkRecipeRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 6 {
		return errors.New("too many redirects")
	}
	if err := validateRecipeURL(req.URL); err != nil {
		return err
	}
	req.Header.Del("Referer")
	_, err := resolvePublicHost(req.Context(), req.URL.Hostname())
	return err
}

var recipeClient = &http.Client{
	Timeout:       12 * time.Second,
	CheckRedirect: checkRecipeRedirect,
	Transport: &http.Transport{
		DialContext:            dialRecipeHost,
		DisableKeepAlives:      true,
		TLSHandshakeTimeout:    4 * time.Second,
		ResponseHeaderTimeout:  6 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	},
}

func fetchRecipeResource(ctx context.Context, link, accept string, client *http.Client) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if err != nil {
		return nil, errPublicURL
	}
	req.URL.Fragment = ""
	if err := validateRecipeURL(req.URL); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "MyRecipes/1.0")
	req.Header.Set("Accept", accept)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("recipe website returned HTTP %d", resp.StatusCode)
	}
	return resp, nil
}

func fetchRecipeHTML(ctx context.Context, link string, client *http.Client) ([]byte, string, string, error) {
	resp, err := fetchRecipeResource(ctx, link, "text/html, application/xhtml+xml", client)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()
	kind, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if header := resp.Header.Get("Content-Type"); header != "" && (err != nil || (kind != "text/html" && kind != "application/xhtml+xml")) {
		return nil, "", "", errors.New("response is not HTML")
	}
	html, err := io.ReadAll(io.LimitReader(resp.Body, maxLinkHTML+1))
	if err != nil || len(html) == 0 || len(html) > maxLinkHTML {
		return nil, "", "", errors.New("could not read HTML within the download limit")
	}
	finalURL := *resp.Request.URL
	finalURL.Fragment = ""
	return html, finalURL.String(), params["charset"], nil
}
