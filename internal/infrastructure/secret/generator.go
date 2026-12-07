package secret

import (
	"io"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
)

const randomFailureMessage = "secret: random source failed"

type Generator struct {
	random io.Reader
}

func NewGenerator(reader io.Reader) *Generator {
	return &Generator{random: reader}
}

func (g *Generator) NewToken() token.Token {
	var raw [token.Size]byte
	if _, err := io.ReadFull(g.random, raw[:]); err != nil {
		panic(randomFailureMessage)
	}
	return token.NewToken(raw)
}
