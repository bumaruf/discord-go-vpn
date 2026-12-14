package config

import (
	"reflect"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	for name, value := range map[string]string{
		"VPN_PANEL_SECRET": "panel-secret",
		"VPN_LIVE_SECRET":  "live-secret",
		"PANEL_ORIGIN":     "https://panel.example.com",
		"MONGODB_URI":      "mongodb://localhost:27017",
		"MONGODB_DB":       "vpn_test",
		"WG_SUBNET":        "10.8.0.0/24",
		"RESEND_API_KEY":   "re_key",
		"RESEND_API_URL":   "http://127.0.0.1:9/emails",
		"MAIL_FROM":        "Go VPN <login@example.com>",
		"APP_URL":          "https://vpn.example.com",
		"ADMIN_EMAILS":     " a@example.com, ,b@example.com ",
		"LEGACY_CUTOFF":    "2027-03-01",
	} {
		t.Setenv(name, value)
	}

	want := Config{
		PanelSecret:   "panel-secret",
		LiveSecret:    "live-secret",
		PanelOrigin:   "https://panel.example.com",
		MongoURI:      "mongodb://localhost:27017",
		MongoDatabase: "vpn_test",
		WGSubnet:      "10.8.0.0/24",
		ResendAPIKey:  "re_key",
		ResendURL:     "http://127.0.0.1:9/emails",
		MailFrom:      "Go VPN <login@example.com>",
		AppURL:        "https://vpn.example.com",
		AdminEmails:   []string{"a@example.com", "b@example.com"},
		LegacyCutoff:  "2027-03-01",
	}
	if got := Load(); !reflect.DeepEqual(got, want) {
		t.Errorf("Load() = %+v, want %+v", got, want)
	}
}

func TestWGSubnetPrefix(t *testing.T) {
	for subnet, want := range map[string]string{
		"":             "10.9.0.0/24",
		"10.8.0.0/24":  "10.8.0.0/24",
		"10.8.0.1/24":  "",
		"10.8.0.0/16":  "",
		"fd00::/120":   "",
		"not a subnet": "",
	} {
		got, err := Config{WGSubnet: subnet}.WGSubnetPrefix()
		if want == "" {
			if err == nil {
				t.Errorf("WGSubnetPrefix(%q) = %v, want an error", subnet, got)
			}
			continue
		}
		if err != nil || got.String() != want {
			t.Errorf("WGSubnetPrefix(%q) = %v, %v; want %s", subnet, got, err, want)
		}
	}
}

func TestLegacyCutoffTime(t *testing.T) {
	for raw, want := range map[string]string{
		"":                     "0001-01-01T00:00:00Z",
		"2027-03-01":           "2027-03-01T00:00:00Z",
		"2027-03-01T12:00:00Z": "2027-03-01T12:00:00Z",
		"março":                "",
	} {
		got, err := Config{LegacyCutoff: raw}.LegacyCutoffTime()
		if want == "" {
			if err == nil {
				t.Errorf("LegacyCutoffTime(%q) = %v, want an error", raw, got)
			}
			continue
		}
		if err != nil || got.UTC().Format("2006-01-02T15:04:05Z07:00") != want {
			t.Errorf("LegacyCutoffTime(%q) = %v, %v; want %s", raw, got, err, want)
		}
	}
}
