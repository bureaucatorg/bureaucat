package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"

	"bureaucat/internal/store"
)

const (
	SettingsKey = "webhooks"

	maxURLLength = 2048
	maxCIDRs     = 100
)

var (
	errInternalAddress = errors.New("this address is on an internal network that isn't allowed; ask an instance admin to allow it")
	errHTTPNotAllowed  = errors.New("http:// URLs aren't allowed; use https:// or ask an instance admin to allow http")
)

// Settings is the instance-wide destination policy. The zero value is the default: public https only.
type Settings struct {
	AllowHTTP            bool     `json:"allow_http"`
	AllowedInternalCIDRs []string `json:"allowed_internal_cidrs"`
}

// LoadSettings reads the policy. On failure callers must not send.
func LoadSettings(ctx context.Context, q store.Querier) (Settings, error) {
	s := Settings{AllowedInternalCIDRs: []string{}}
	row, err := q.GetSetting(ctx, SettingsKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal(row.Value, &s)
	return s, err
}

// Normalize validates the CIDRs and rewrites them in canonical form; a bare IP becomes a single-address range.
func (s Settings) Normalize() (Settings, error) {
	out := Settings{AllowHTTP: s.AllowHTTP, AllowedInternalCIDRs: []string{}}
	for _, raw := range s.AllowedInternalCIDRs {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		p, err := parseCIDR(raw)
		if err != nil {
			return s, fmt.Errorf("%q is not a valid CIDR such as 10.20.0.0/16", raw)
		}
		if v := p.String(); !slices.Contains(out.AllowedInternalCIDRs, v) {
			out.AllowedInternalCIDRs = append(out.AllowedInternalCIDRs, v)
		}
	}
	if len(out.AllowedInternalCIDRs) > maxCIDRs {
		return s, fmt.Errorf("at most %d CIDRs are allowed", maxCIDRs)
	}
	return out, nil
}

func parseCIDR(raw string) (netip.Prefix, error) {
	if addr, err := netip.ParseAddr(raw); err == nil {
		addr = addr.Unmap().WithZone("")
		return netip.PrefixFrom(addr, addr.BitLen()), nil
	}
	p, err := netip.ParsePrefix(raw)
	if err != nil {
		return p, err
	}
	if p.Addr().Is4In6() {
		return p, errors.New("use the IPv4 form")
	}
	return p.Masked(), nil
}

// reservedRanges are non-public ranges netip has no predicate for. The IPv6 ones can embed an internal IPv4.
var reservedRanges = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/23"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("fec0::/10"),
}

func isInternal(addr netip.Addr) bool {
	if addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	return slices.ContainsFunc(reservedRanges, func(p netip.Prefix) bool { return p.Contains(addr) })
}

// checkAddr allows public addresses, and internal ones only inside an allowed CIDR.
func (s Settings) checkAddr(addr netip.Addr) error {
	addr = addr.Unmap().WithZone("")
	if !isInternal(addr) {
		return nil
	}
	for _, raw := range s.AllowedInternalCIDRs {
		if p, err := parseCIDR(raw); err == nil && p.Contains(addr) {
			return nil
		}
	}
	return errInternalAddress
}

func (s Settings) checkScheme(u *url.URL) error {
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		if s.AllowHTTP {
			return nil
		}
		return errHTTPNotAllowed
	}
	return errors.New("the URL must start with https://")
}

// CheckURL validates a URL an admin enters, resolving its host to catch blocked networks early.
func (s Settings) CheckURL(ctx context.Context, raw string) error {
	if len(raw) > maxURLLength {
		return fmt.Errorf("the URL must be at most %d characters", maxURLLength)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" {
		return errors.New("enter a full URL such as https://example.com/webhook")
	}
	if err := s.checkScheme(u); err != nil {
		return err
	}
	if u.User != nil {
		return errors.New("the URL can't contain a username or password")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, "ip", u.Hostname())
	if err != nil || len(addrs) == 0 {
		return fmt.Errorf("could not resolve %s", u.Hostname())
	}
	for _, addr := range addrs {
		if err := s.checkAddr(addr); err != nil {
			return err
		}
	}
	return nil
}

// client refuses blocked addresses at connect time, so DNS changes after CheckURL don't get through.
// Proxies and redirects are off because either would bypass that check.
func (s Settings) client() *http.Client {
	dialer := &net.Dialer{
		Timeout: 5 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			return s.checkAddr(ap.Addr())
		},
	}
	return &http.Client{
		Timeout: sendTimeout,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			DisableKeepAlives:     true,
			MaxResponseHeaderBytes: 64 << 10,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
