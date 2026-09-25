package identifier

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"io"
	"time"
)

const (
	uuidSize         = 16
	timestampSize    = 6
	versionSeven     = 0x70
	versionMask      = 0x0f
	variantRFC9562   = 0x80
	variantMask      = 0x3f
	versionByte      = 6
	variantByte      = 8
	randomFailureMessage = "identifier: random source failed"
)

type Generator struct {
	now    func() time.Time
	random io.Reader
}

func New() *Generator {
	return NewWith(time.Now, rand.Reader)
}

func NewWith(now func() time.Time, random io.Reader) *Generator {
	return &Generator{now: now, random: random}
}

func (g *Generator) New() string {
	var id [uuidSize]byte
	var milliseconds [8]byte
	binary.BigEndian.PutUint64(milliseconds[:], uint64(g.now().UnixMilli()))
	copy(id[:timestampSize], milliseconds[8-timestampSize:])
	if _, err := io.ReadFull(g.random, id[timestampSize:]); err != nil {
		panic(randomFailureMessage)
	}
	id[versionByte] = id[versionByte]&versionMask | versionSeven
	id[variantByte] = id[variantByte]&variantMask | variantRFC9562
	return formatUUID(id)
}

func formatUUID(id [uuidSize]byte) string {
	text := hex.EncodeToString(id[:])
	return text[0:8] + "-" + text[8:12] + "-" + text[12:16] + "-" + text[16:20] + "-" + text[20:32]
}
