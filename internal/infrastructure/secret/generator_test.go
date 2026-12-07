package secret

import (
	"bytes"
	"crypto/rand"
	"io"
	"testing"
	"testing/iotest"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/token"
	"github.com/UrielJaloto/quiet-analytics/internal/services/apikey"
	"github.com/UrielJaloto/quiet-analytics/internal/services/auth"
)

var (
	_ auth.TokenGenerator   = (*Generator)(nil)
	_ apikey.TokenGenerator = (*Generator)(nil)
)

func TestGenerator_NewToken_UsesThirtyTwoBytes(t *testing.T) {
	generator := NewGenerator(bytes.NewReader(make([]byte, 33)))

	if got, want := generator.NewToken(), token.NewToken([token.Size]byte{}); got != want {
		t.Errorf("New = %s, want %s", got, want)
	}
}

func TestGenerator_NewToken_DefaultParses(t *testing.T) {
	got := NewGenerator(rand.Reader).NewToken()

	if _, err := token.Parse(got.String()); err != nil {
		t.Errorf("token.Parse(%s) = %v, want nil", got, err)
	}
}

func TestGenerator_NewToken_ReaderFails_Panics(t *testing.T) {
	generator := NewGenerator(iotest.ErrReader(io.ErrUnexpectedEOF))
	defer func() {
		if recovered := recover(); recovered != "secret: random source failed" {
			t.Errorf("panic = %v, want secret: random source failed", recovered)
		}
	}()

	generator.NewToken()
}
