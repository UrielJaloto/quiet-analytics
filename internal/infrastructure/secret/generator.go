package secret

import (
	"crypto/rand"
	"io"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const randomFailureMessage = "secret: random source failed"

type Generator struct {
	random io.Reader
}

func New() *Generator {
	return NewWith(rand.Reader)
}

func NewWith(reader io.Reader) *Generator {
	return &Generator{random: reader}
}

func (g *Generator) New() token.Token {
	var raw [token.Size]byte
	if _, err := io.ReadFull(g.random, raw[:]); err != nil {
		panic(randomFailureMessage)
	}
	return token.New(raw)
}
