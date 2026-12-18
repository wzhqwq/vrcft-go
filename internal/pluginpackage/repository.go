package pluginpackage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"
)

// Repository fetches an explicitly requested index and individual archives.
// The zero value uses direct HTTPS connections to public addresses.
type Repository struct{ Transport http.RoundTripper }

type Release struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
	File    string `json:"file"`
	SHA256  string `json:"sha256"`
	index   *url.URL
}

func (r Release) Origin() string { return r.index.String() }

var ErrRepository = errors.New("invalid repository or archive")
var hostLabel = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func repositoryURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Scheme != "https" || u.User != nil || u.Host != u.Hostname() || len(u.Host) > 253 || !strings.Contains(u.Host, ".") || net.ParseIP(u.Host) != nil || strings.ContainsAny(raw, "?#%") || !strings.HasSuffix(u.Path, ".json") || validPath(strings.TrimPrefix(u.Path, "/")) != nil {
		return nil, ErrRepository
	}
	for _, label := range strings.Split(u.Host, ".") {
		if !hostLabel.MatchString(label) {
			return nil, ErrRepository
		}
	}
	u.Host = strings.ToLower(u.Host)
	return u, nil
}

var specialNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}

func publicAddress(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.Zone() != "" {
		return false
	}
	if addr.Is6() && !netip.MustParsePrefix("2000::/3").Contains(addr) {
		return false
	}
	for _, block := range specialNetworks {
		if block.Contains(addr) {
			return false
		}
	}
	return true
}

// Resolve once and dial the checked literal. TLS still checks the original hostname.
func dialRepository(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, ErrRepository
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host+".")
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 5 * time.Second}
	for _, ip := range ips {
		if !publicAddress(ip) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, ErrRepository
}

var repositoryTransport = &http.Transport{DialContext: dialRepository, DisableCompression: true, DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10, TLSHandshakeTimeout: 10 * time.Second}

func (r Repository) fetch(ctx context.Context, u *url.URL, limit int64, out io.Writer) error {
	transport := r.Transport
	if transport == nil {
		transport = repositoryTransport
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return err
	}
	// One round trip, without redirects, cookies or proxy credentials.
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength > limit {
		return ErrRepository
	}
	n, err := io.Copy(out, io.LimitReader(resp.Body, limit+1))
	if err != nil || n > limit {
		return ErrRepository
	}
	return nil
}

func (v Release) valid() bool {
	for _, s := range []string{v.ID, v.Name, v.Version} {
		if len(s) > 256 || strings.TrimSpace(s) == "" || strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
			return false
		}
	}
	hash, err := hex.DecodeString(v.SHA256)
	return err == nil && len(hash) == sha256.Size && v.SHA256 == strings.ToLower(v.SHA256) && componentPattern.MatchString(v.File) && validPath(v.File) == nil && strings.HasSuffix(v.File, ".zip")
}

func (r Repository) List(ctx context.Context, raw string) ([]Release, error) {
	u, err := repositoryURL(raw)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var buf bytes.Buffer
	if err = r.fetch(ctx, u, 1<<20, &buf); err != nil {
		return nil, err
	}
	var index repositoryIndex
	if decodeStrict(buf.Bytes(), &index) != nil || index.Schema != 1 || index.Packages == nil || len(index.Packages) > 256 {
		return nil, ErrRepository
	}
	if !index.valid() {
		return nil, ErrRepository
	}
	for i := range index.Packages {
		v := &index.Packages[i]
		v.index = u
	}
	return index.Packages, nil
}

// Download transfers ownership of the temporary file only after both the ZIP
// hash and the inspected manifest match the selected index record.
func (r Repository) Download(ctx context.Context, v Release, dir string) (string, Preview, error) {
	if v.index == nil || !v.valid() {
		return "", Preview{}, ErrRepository
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	f, err := os.CreateTemp(dir, "vrcft-package-*.zip")
	if err != nil {
		return "", Preview{}, err
	}
	keep := false
	defer func() {
		if !keep {
			os.Remove(f.Name())
		}
	}()
	hash := sha256.New()
	err = r.fetch(ctx, v.index.ResolveReference(&url.URL{Path: v.File}), maxTotalBytes+(2<<20), io.MultiWriter(f, hash))
	if errors.Join(err, f.Close()) != nil || hex.EncodeToString(hash.Sum(nil)) != v.SHA256 {
		return "", Preview{}, ErrRepository
	}
	p, err := Inspect(f.Name())
	if err != nil || ctx.Err() != nil || p.Manifest.ID != v.ID || p.Manifest.Name != v.Name || p.Manifest.Version != v.Version {
		return "", Preview{}, ErrRepository
	}
	keep = true
	return f.Name(), p, nil
}
