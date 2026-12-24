package config

import (
	"fmt"
	"net/netip"
	"os"
	"strings"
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
	// AppURL is where the panel's public files live, such as the emails' icon.
	AppURL string
	// AdminEmails may sign up without access key and always hold the admin role.
	AdminEmails []string

	// SentryDSN is where the error reports go; empty sends none.
	SentryDSN string
	// SentryEnvironment tells the preview server from production, the default.
	SentryEnvironment string
	// Release is the commit deployed.
	Release string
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

		SentryDSN:         os.Getenv("SENTRY_DSN"),
		SentryEnvironment: os.Getenv("SENTRY_ENVIRONMENT"),
		Release:           os.Getenv("PROVISIOND_TAG"),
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
