package geoip

import (
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/UrielJaloto/quiet-analytics/internal/services/client"
)

var _ client.GeoLocator = (*Database)(nil)

const smallCSV = "8.8.8.0,8.8.8.255,US\n1.0.0.0,1.0.0.255,AU\n2001:4860::,2001:4860:ffff:ffff:ffff:ffff:ffff:ffff,US\n"

var smallCSVCountries = map[string]string{
	"8.8.8.8": "US", "1.0.0.0": "AU", "1.0.0.255": "AU", "1.0.1.0": "ZZ", "0.255.255.255": "ZZ",
	"::ffff:8.8.8.8": "US", "2001:4860::8888": "US", "2001:db8::1": "ZZ", "2001:4800::1": "ZZ",
}

func writeFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeGzip(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := gzip.NewWriter(file)
	if _, err := writer.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func open(t *testing.T, path string) *Database {
	t.Helper()
	database := NewDatabase(path)
	if err := database.Open(context.Background()); err != nil {
		t.Fatalf("Open = %v", err)
	}
	return database
}

func assertCountries(t *testing.T, database *Database, want map[string]string) {
	t.Helper()
	for address, country := range want {
		if got := database.Country(netip.MustParseAddr(address)); got != country {
			t.Errorf("Country(%s) = %s, want %s", address, got, country)
		}
	}
}

func TestOpen_EmptyPath_AllZZ(t *testing.T) {
	assertCountries(t, open(t, ""), map[string]string{"8.8.8.8": "ZZ", "2001:4860::8888": "ZZ"})
}

func TestCountry_SmallCSV(t *testing.T) {
	assertCountries(t, open(t, writeFile(t, "dbip.csv", smallCSV)), smallCSVCountries)
}

func TestCountry_PrivateAndLoopback_ZZ(t *testing.T) {
	database := open(t, writeFile(t, "dbip.csv", "0.0.0.0,255.255.255.255,US\n::,ffff:ffff:ffff:ffff:ffff:ffff:ffff:ffff,US\n"))
	for _, address := range []string{"10.0.0.1", "192.168.1.1", "127.0.0.1", "::1", "fe80::1", "169.254.1.1", "ff02::1", "0.0.0.0", "::"} {
		if got := database.Country(netip.MustParseAddr(address)); got != "ZZ" {
			t.Errorf("Country(%s) = %s, want ZZ", address, got)
		}
	}
	if got := database.Country(netip.Addr{}); got != "ZZ" {
		t.Errorf("Country(zero) = %s, want ZZ", got)
	}
}

func TestOpen_Gzip(t *testing.T) {
	assertCountries(t, open(t, writeGzip(t, "dbip.csv.gz", smallCSV)), smallCSVCountries)
}

func TestOpen_Malformed_ReturnsErr(t *testing.T) {
	cases := []struct {
		name        string
		content     string
		wantMessage string
	}{
		{name: "bad address", content: "1.0.0.0,1.0.0.255,AU\nx,8.8.8.255,US\n", wantMessage: "geoip line 2: malformed geoip database"},
		{name: "bad end address", content: "8.8.8.0,y,US\n", wantMessage: "geoip line 1: malformed geoip database"},
		{name: "mixed families", content: "8.8.8.8,::1,US\n", wantMessage: "geoip line 1: malformed geoip database"},
		{name: "start after end", content: "8.8.8.255,8.8.8.0,US\n", wantMessage: "geoip line 1: malformed geoip database"},
		{name: "country", content: "8.8.8.0,8.8.8.255,usa\n", wantMessage: "geoip line 1: malformed geoip database"},
		{name: "fields", content: "8.8.8.0,8.8.8.255\n", wantMessage: "geoip line 1: malformed geoip database"},
		{name: "empty file", content: "", wantMessage: "malformed geoip database"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			database, err := loadDatabase(writeFile(t, "dbip.csv", testCase.content))

			if database != nil || !errors.Is(err, ErrMalformed) || err.Error() != testCase.wantMessage {
				t.Errorf("Open = %v, %v; want %q", database, err, testCase.wantMessage)
			}
		})
	}
}

func TestOpen_GzipCorrupt_ReturnsErr(t *testing.T) {
	database, err := loadDatabase(writeFile(t, "dbip.csv.gz", "not gzip"))

	if database != nil || err == nil || !strings.HasPrefix(err.Error(), "open geoip: ") {
		t.Errorf("Open = %v, %v; want an open geoip error", database, err)
	}
}

func TestOpen_MissingFile_ReturnsErr(t *testing.T) {
	database := NewDatabase(filepath.Join(t.TempDir(), "missing.csv"))

	err := database.Open(context.Background())

	if !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), "open geoip: ") || database.Close() != nil {
		t.Errorf("Open = %v; want open geoip wrapping fs.ErrNotExist", err)
	}
}

func BenchmarkCountry_IPv4(b *testing.B) {
	database := &Database{ipv4: make([]ipv4Span, 500000)}
	for index := range database.ipv4 {
		start := uint32(index) * 256
		database.ipv4[index] = ipv4Span{start: start, end: start + 255, country: "US"}
	}
	var address [4]byte
	binary.BigEndian.PutUint32(address[:], 250000*256+7)
	clientAddress := netip.AddrFrom4(address)
	for b.Loop() {
		database.Country(clientAddress)
	}
}
