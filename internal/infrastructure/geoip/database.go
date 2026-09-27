package geoip

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"regexp"
	"sort"
	"strings"
)

const (
	UnknownCountry = "ZZ"
	gzipSuffix     = ".gz"
	csvFields      = 3
)

var ErrMalformed = errors.New("malformed geoip database")

var countryPattern = regexp.MustCompile(`^[A-Z]{2}$`)

type ipv4Span struct {
	start, end uint32
	country    string
}

type ipv6Span struct {
	start, end [16]byte
	country    string
}

type Database struct {
	ipv4 []ipv4Span
	ipv6 []ipv6Span
}

func Empty() *Database {
	return &Database{}
}

func Open(path string) (*Database, error) {
	if path == "" {
		return Empty(), nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open geoip: %w", err)
	}
	defer file.Close()
	if !strings.HasSuffix(path, gzipSuffix) {
		return parseDatabase(file)
	}
	unzipped, err := gzip.NewReader(file)
	if err != nil {
		return nil, fmt.Errorf("open geoip: %w", err)
	}
	return parseDatabase(unzipped)
}

func (d *Database) Country(ip netip.Addr) string {
	ip = ip.Unmap()
	if !isPublic(ip) {
		return UnknownCountry
	}
	if ip.Is4() {
		return d.country4(ip.As4())
	}
	return d.country6(ip.As16())
}

func (d *Database) country4(address [4]byte) string {
	value := binary.BigEndian.Uint32(address[:])
	index := sort.Search(len(d.ipv4), func(index int) bool { return d.ipv4[index].start > value }) - 1
	if index < 0 || value > d.ipv4[index].end {
		return UnknownCountry
	}
	return d.ipv4[index].country
}

func (d *Database) country6(address [16]byte) string {
	index := sort.Search(len(d.ipv6), func(index int) bool { return bytes.Compare(d.ipv6[index].start[:], address[:]) > 0 }) - 1
	if index < 0 || bytes.Compare(address[:], d.ipv6[index].end[:]) > 0 {
		return UnknownCountry
	}
	return d.ipv6[index].country
}

func isPublic(ip netip.Addr) bool {
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsLoopback() {
		return false
	}
	return !ip.IsPrivate() && !ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast()
}

func parseDatabase(source io.Reader) (*Database, error) {
	reader := csv.NewReader(source)
	reader.FieldsPerRecord = csvFields
	reader.ReuseRecord = true
	database := &Database{}
	for line := 1; ; line++ {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil || database.addSpan(record) != nil {
			return nil, fmt.Errorf("geoip line %d: %w", line, ErrMalformed)
		}
	}
	if len(database.ipv4) == 0 && len(database.ipv6) == 0 {
		return nil, ErrMalformed
	}
	database.sortSpans()
	return database, nil
}

func (d *Database) addSpan(record []string) error {
	start, startErr := netip.ParseAddr(record[0])
	end, endErr := netip.ParseAddr(record[1])
	country := record[2]
	if startErr != nil || endErr != nil || !countryPattern.MatchString(country) {
		return ErrMalformed
	}
	if start.Is4() != end.Is4() || start.Compare(end) > 0 {
		return ErrMalformed
	}
	if start.Is4() {
		d.ipv4 = append(d.ipv4, ipv4Span{start: toUint32(start), end: toUint32(end), country: country})
		return nil
	}
	d.ipv6 = append(d.ipv6, ipv6Span{start: start.As16(), end: end.As16(), country: country})
	return nil
}

func (d *Database) sortSpans() {
	sort.Slice(d.ipv4, func(index, j int) bool { return d.ipv4[index].start < d.ipv4[j].start })
	sort.Slice(d.ipv6, func(index, j int) bool { return bytes.Compare(d.ipv6[index].start[:], d.ipv6[j].start[:]) < 0 })
}

func toUint32(ip netip.Addr) uint32 {
	address := ip.As4()
	return binary.BigEndian.Uint32(address[:])
}
