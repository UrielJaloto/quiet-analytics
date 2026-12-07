package geoip

import (
	"bytes"
	"compress/gzip"
	"context"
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
	path string
	ipv4 []ipv4Span
	ipv6 []ipv6Span
}

func NewDatabase(path string) *Database {
	return &Database{path: path}
}

func (d *Database) Open(context.Context) error {
	if d.path == "" {
		return nil
	}
	loaded, err := loadDatabase(d.path)
	if err != nil {
		return err
	}
	d.ipv4, d.ipv6 = loaded.ipv4, loaded.ipv6
	return nil
}

func (d *Database) Close() error {
	return nil
}

func loadDatabase(path string) (*Database, error) {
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

func (d *Database) Country(address netip.Addr) string {
	address = address.Unmap()
	if !isPublic(address) {
		return UnknownCountry
	}
	if address.Is4() {
		return d.country4(address.As4())
	}
	return d.country6(address.As16())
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

func isPublic(address netip.Addr) bool {
	if !address.IsValid() || address.IsUnspecified() || address.IsLoopback() {
		return false
	}
	return !address.IsPrivate() && !address.IsLinkLocalUnicast() && !address.IsLinkLocalMulticast()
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
	sort.Slice(d.ipv4, func(first, second int) bool { return d.ipv4[first].start < d.ipv4[second].start })
	sort.Slice(d.ipv6, func(first, second int) bool {
		return bytes.Compare(d.ipv6[first].start[:], d.ipv6[second].start[:]) < 0
	})
}

func toUint32(clientAddress netip.Addr) uint32 {
	address := clientAddress.As4()
	return binary.BigEndian.Uint32(address[:])
}
