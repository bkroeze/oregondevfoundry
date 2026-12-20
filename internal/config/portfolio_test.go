package config

import (
	"strings"
	"testing"
)

// OREG-12: the portfolio must be disabled unless explicitly enabled.
func TestPortfolioFeatureGate(t *testing.T) {
	for _, name := range []string{"MAILGUN_API_KEY", "MAILGUN_DOMAIN", "CONTACT_TO", "CONTACT_FROM", "TURNSTILE_SITE_KEY", "TURNSTILE_SECRET_KEY"} {
		t.Setenv(name, "value")
	}
	for _, tc := range []struct {
		value            string
		enabled, invalid bool
	}{{"", false, false}, {"true", true, false}, {"false", false, false}, {"sometimes", false, true}} {
		t.Setenv("PORTFOLIO_ENABLED", tc.value)
		cfg, err := Load()
		if tc.invalid {
			if err == nil || !strings.Contains(err.Error(), "PORTFOLIO_ENABLED") {
				t.Fatalf("%q: %v", tc.value, err)
			}
			continue
		}
		if err != nil || cfg.PortfolioEnabled != tc.enabled {
			t.Fatalf("%q: enabled=%v err=%v", tc.value, cfg.PortfolioEnabled, err)
		}
	}
}
