package identifier

import (
	"encoding/binary"
	"encoding/hex"
	"io"
	"strings"
	"time"
)

const (
	uuidSize             = 16
	timestampSize        = 6
	versionSeven         = 0x70
	versionMask          = 0x0f
	variantRFC9562       = 0x80
	variantMask          = 0x3f
	versionByte          = 6
	variantByte          = 8
	randomFailureMessage = "identifier: random source failed"
	millisecondsSize     = 8
)

var hyphenAfter = [...]int{8, 12, 16, 20}

type Clock interface {
	Now() time.Time
}

type Generator struct {
	clock  Clock
	random io.Reader
}

func NewGenerator(clock Clock, random io.Reader) *Generator {
	return &Generator{clock: clock, random: random}
}

func (g *Generator) NewID() string {
	var id [uuidSize]byte
	var milliseconds [millisecondsSize]byte
	binary.BigEndian.PutUint64(milliseconds[:], uint64(g.clock.Now().UnixMilli()))
	copy(id[:timestampSize], milliseconds[millisecondsSize-timestampSize:])
	if _, err := io.ReadFull(g.random, id[timestampSize:]); err != nil {
		panic(randomFailureMessage)
	}
	id[versionByte] = id[versionByte]&versionMask | versionSeven
	id[variantByte] = id[variantByte]&variantMask | variantRFC9562
	return formatUUID(id)
}

func formatUUID(id [uuidSize]byte) string {
	text := hex.EncodeToString(id[:])
	var formatted strings.Builder
	start := 0
	for _, end := range hyphenAfter {
		formatted.WriteString(text[start:end] + "-")
		start = end
	}
	formatted.WriteString(text[start:])
	return formatted.String()
}
