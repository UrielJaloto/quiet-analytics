package passwordhash

import (
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/UrielJaloto/quiet-analytics/internal/domain/account"
)

const DummyHash = "$argon2id$v=19$m=19456,t=2,p=1$AAAAAAAAAAAAAAAAAAAAAA$v0b1Qkhr1Wg4Y7xPEkv+V2Q9KwYw1/LVwKHe2rWQSpY"

const (
	paramsField   = 3
	saltField     = 4
	keyField      = 5
	saltSize      = 16
	keySize       = 32
	memoryKiB     = 19456
	iterations    = 2
	parallelism   = 1
	algorithm     = "argon2id"
	versionField  = "v=19"
	paramsFormat  = "m=%d,t=%d,p=%d"
	hashSeparator = "$"
	hashParts     = 6
)

var ErrMalformedHash = errors.New("malformed password hash")

type Hasher struct {
	random io.Reader
}

func NewHasher(reader io.Reader) *Hasher {
	return &Hasher{random: reader}
}

func (h *Hasher) Hash(password account.Password) (string, error) {
	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(h.random, salt); err != nil {
		return "", fmt.Errorf("read salt: %w", err)
	}
	stored := storedHash{memory: memoryKiB, iterations: iterations, parallelism: parallelism, salt: salt}
	stored.key = stored.derive(string(password), keySize)
	return stored.String(), nil
}

func (h *Hasher) Matches(encoded string, plain string) (bool, error) {
	stored, err := parseStoredHash(encoded)
	if err != nil {
		return false, err
	}
	derived := stored.derive(plain, uint32(len(stored.key)))
	return subtle.ConstantTimeCompare(derived, stored.key) == 1, nil
}

type storedHash struct {
	memory      uint32
	iterations  uint32
	parallelism uint8
	salt        []byte
	key         []byte
}

func parseStoredHash(encoded string) (storedHash, error) {
	parts := strings.Split(encoded, hashSeparator)
	if !hasArgon2idHeader(parts) {
		return storedHash{}, ErrMalformedHash
	}
	var stored storedHash
	if _, err := fmt.Sscanf(parts[paramsField], paramsFormat, &stored.memory, &stored.iterations, &stored.parallelism); err != nil || !stored.hasCost() {
		return storedHash{}, ErrMalformedHash
	}
	salt, saltErr := base64.RawStdEncoding.DecodeString(parts[saltField])
	key, keyErr := base64.RawStdEncoding.DecodeString(parts[keyField])
	if saltErr != nil || keyErr != nil || len(key) == 0 {
		return storedHash{}, ErrMalformedHash
	}
	stored.salt, stored.key = salt, key
	return stored, nil
}

func (s storedHash) derive(plain string, size uint32) []byte {
	return argon2.IDKey([]byte(plain), s.salt, s.iterations, s.memory, s.parallelism, size)
}

func (s storedHash) String() string {
	params := fmt.Sprintf(paramsFormat, s.memory, s.iterations, s.parallelism)
	encode := base64.RawStdEncoding.EncodeToString
	return strings.Join([]string{"", algorithm, versionField, params, encode(s.salt), encode(s.key)}, hashSeparator)
}

func hasArgon2idHeader(parts []string) bool {
	return len(parts) == hashParts && parts[0] == "" && parts[1] == algorithm && parts[2] == versionField
}

func (s storedHash) hasCost() bool {
	return s.memory > 0 && s.iterations > 0 && s.parallelism > 0
}
