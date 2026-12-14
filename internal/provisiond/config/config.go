package config

import (
	"fmt"
	"net/netip"
	"os"
	"strings"
	"time"
)

const defaultMongoDatabase = "vpn"

// DefaultWGSubnet is also the default of server/wg-up.sh, which gives the interface its .1.
var DefaultWGSubnet = netip.MustParsePrefix("10.9.0.0/24")

// Config holds the environment, loaded once at startup. Empty fields mean the
// default, so a zero Config is what an empty environment loads.
type Config struct {
	PanelSecret string
	LiveSecret  string
	PanelOrigin string

	MongoURI      string
	MongoDatabase string

	WGSubnet string

	// ResendAPIKey sends the login emails; without it they only go to the log.
	ResendAPIKey string
	// ResendURL replaces the Resend API's address; the end-to-end tests point it at a fake.
	ResendURL string
	MailFrom  string
	// AppURL is where the public pages live (invite, room and login links).
	AppURL string
	// AdminEmails may sign up without invite and always hold the admin role.
	AdminEmails []string
	// BetaEmails, when set, close the v2 to everyone else (account.Options.BetaEmails).
	BetaEmails []string
	// LegacyCutoff is when dgv1_ connection tokens stop working, as a date or an RFC 3339 time;
	// empty keeps them working.
	LegacyCutoff string
}

// Load is the only reader of the environment.
func Load() Config {
	return Config{
		PanelSecret:   os.Getenv("VPN_PANEL_SECRET"),
		LiveSecret:    os.Getenv("VPN_LIVE_SECRET"),
		PanelOrigin:   os.Getenv("PANEL_ORIGIN"),
		MongoURI:      os.Getenv("MONGODB_URI"),
		MongoDatabase: os.Getenv("MONGODB_DB"),
		WGSubnet:      os.Getenv("WG_SUBNET"),
		ResendAPIKey:  os.Getenv("RESEND_API_KEY"),
		ResendURL:     os.Getenv("RESEND_API_URL"),
		MailFrom:      os.Getenv("MAIL_FROM"),
		AppURL:        os.Getenv("APP_URL"),
		AdminEmails:   splitList(os.Getenv("ADMIN_EMAILS")),
		BetaEmails:    splitList(os.Getenv("BETA_EMAILS")),
		LegacyCutoff:  os.Getenv("LEGACY_CUTOFF"),
	}
}

func splitList(raw string) []string {
	var items []string
	for item := range strings.SplitSeq(raw, ",") {
		if item = strings.TrimSpace(item); item != "" {
			items = append(items, item)
		}
	}
	return items
}

// LegacyCutoffTime parses LegacyCutoff; a bare date means its midnight in UTC. The zero time
// means no cutoff.
func (c Config) LegacyCutoffTime() (time.Time, error) {
	if c.LegacyCutoff == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse(time.DateOnly, c.LegacyCutoff); err == nil {
		return t, nil
	}
	t, err := time.Parse(time.RFC3339, c.LegacyCutoff)
	if err != nil {
		return time.Time{}, fmt.Errorf("LEGACY_CUTOFF = %q, want a date such as 2027-03-01", c.LegacyCutoff)
	}
	return t, nil
}

func (c Config) MongoDatabaseName() string {
	if c.MongoDatabase == "" {
		return defaultMongoDatabase
	}
	return c.MongoDatabase
}

// WGSubnetPrefix is the tunnel subnet the lease addresses come from. It must be an IPv4 /24,
// the only shape server/wg-up.sh writes.
func (c Config) WGSubnetPrefix() (netip.Prefix, error) {
	if c.WGSubnet == "" {
		return DefaultWGSubnet, nil
	}
	prefix, err := netip.ParsePrefix(c.WGSubnet)
	if err != nil || !prefix.Addr().Is4() || prefix.Bits() != 24 || prefix != prefix.Masked() {
		return netip.Prefix{}, fmt.Errorf("WG_SUBNET = %q, want an IPv4 /24 such as %s", c.WGSubnet, DefaultWGSubnet)
	}
	return prefix, nil
}
