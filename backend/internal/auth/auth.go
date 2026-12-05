// Package auth reúne geração e verificação de API keys, senhas, tokens e
// a criptografia das credenciais que o gateway usa para chamar os serviços.
package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

// APIKeyPrefix identifica as keys emitidas pelo gateway.
const APIKeyPrefix = "agw"

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand não falha em sistemas suportados
	}
	return strings.ToLower(b32.EncodeToString(b))
}

// NewAPIKey gera uma key no formato agw_<prefixo>_<segredo>.
// O prefixo é guardado em claro para busca; a key inteira só como hash.
func NewAPIKey() (key, prefix, hash string) {
	prefix = randomToken(5)
	key = fmt.Sprintf("%s_%s_%s", APIKeyPrefix, prefix, randomToken(20))
	return key, prefix, HashToken(key)
}

// ParseAPIKey devolve o prefixo de uma key bem formada.
func ParseAPIKey(key string) (prefix string, ok bool) {
	parts := strings.Split(key, "_")
	if len(parts) != 3 || parts[0] != APIKeyPrefix || parts[1] == "" || parts[2] == "" {
		return "", false
	}
	return parts[1], true
}

// NewOpaqueToken gera um token aleatório (sessões e tokens de registro).
func NewOpaqueToken() (token, hash string) {
	token = randomToken(32)
	return token, HashToken(token)
}

// HashToken é suficiente para segredos de alta entropia gerados aqui.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// EqualHash compara dois hashes em tempo constante.
func EqualHash(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func HashPassword(pw string) (string, error) {
	if len(pw) < 8 {
		return "", errors.New("a senha precisa ter pelo menos 8 caracteres")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(h), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// Sealer criptografa segredos com AES-256-GCM.
type Sealer struct{ aead cipher.AEAD }

func NewSealer(key [32]byte) *Sealer {
	block, err := aes.NewCipher(key[:])
	if err != nil {
		panic(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return &Sealer{aead: aead}
}

func (s *Sealer) Seal(plain string) []byte {
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		panic(err)
	}
	return s.aead.Seal(nonce, nonce, []byte(plain), nil)
}

func (s *Sealer) Open(sealed []byte) (string, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n {
		return "", errors.New("segredo criptografado inválido")
	}
	plain, err := s.aead.Open(nil, sealed[:n], sealed[n:], nil)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
