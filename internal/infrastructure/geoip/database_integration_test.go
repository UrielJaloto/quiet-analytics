//go:build integration

package geoip

import (
	"net/netip"
	"os"
	"testing"
)

func TestOpen_RealFile_KnownValues(t *testing.T) {
	path := os.Getenv("QUIET_TEST_GEOIP_PATH")
	if path == "" {
		t.Fatal("QUIET_TEST_GEOIP_PATH is empty: download the DB-IP country lite file and point the variable to it")
	}
	database, err := loadDatabase(path)
	if err != nil {
		t.Fatalf("Open = %v", err)
	}
	want := map[string]string{
		"8.8.8.8": "US", "200.160.2.3": "BR", "::ffff:200.160.2.3": "BR", "193.0.6.139": "NL",
		"2001:12ff:0:4::22": "BR", "2001:67c:2e8:22::c100:68b": "NL", "10.0.0.1": "ZZ", "127.0.0.1": "ZZ", "::1": "ZZ",
	}
	for address, country := range want {
		if got := database.Country(netip.MustParseAddr(address)); got != country {
			t.Errorf("Country(%s) = %s, want %s", address, got, country)
		}
	}
}
