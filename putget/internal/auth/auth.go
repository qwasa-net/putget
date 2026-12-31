// Package auth checks request access keys.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"strings"
)

// Config holds auth settings.
type Config struct {
	AccessKeyName string   `default:"x-putget-accesskey"`
	Secret        []byte   `default:""`
	SaltLen       int      `default:"2"`
	Valindices    []string `default:""`
	KeyLen        int      `default:"12"`
}

const (
	validateMethod string = "method"
	validateScope  string = "scope"
	validatePath   string = "path"
	validateIP     string = "ip"
)

var scopeCleanRE = regexp.MustCompile("[^a-zA-Z0-9]")

// Authorizer checks access keys.
type Authorizer struct {
	cfg Config
}

// Validate checks config values.
func (c Config) Validate() error {
	if c.SaltLen < 0 {
		return fmt.Errorf("invalid auth.saltLen: want >= 0")
	}
	if c.KeyLen < 1 || c.KeyLen > sha256.Size {
		return fmt.Errorf("invalid auth.keyLen: want 1..%d", sha256.Size)
	}
	return nil
}

// New creates an Authorizer.
func New(cfg Config) *Authorizer {
	return &Authorizer{
		cfg: cfg,
	}
}

// CheckAccess reports whether the request is allowed.
func (a *Authorizer) CheckAccess(req *http.Request) bool {
	if len(a.cfg.Secret) == 0 {
		return true
	}

	accessKey := req.Header.Get(a.cfg.AccessKeyName)
	if a.cfg.SaltLen < 0 || len(accessKey) <= a.cfg.SaltLen {
		return false
	}

	salt := accessKey[:a.cfg.SaltLen]
	sign := accessKey[a.cfg.SaltLen:]

	validand := a.buildPayload(req, salt)
	expectedSign := a.computeHMAC(validand)

	return strings.EqualFold(expectedSign, sign)
}

// GenerateAccessKey returns an access key for the request.
func (a *Authorizer) GenerateAccessKey(method, path, ip, salt string) (string, error) {
	if salt == "" && a.cfg.SaltLen > 0 {
		salt = randomSalt(a.cfg.SaltLen)
	}
	payload := a.buildPayloadFromValues(method, path, ip, salt)
	sign := a.computeHMAC(payload)
	return salt + sign, nil
}

func (a *Authorizer) buildPayload(req *http.Request, salt string) string {
	return a.buildPayloadFromValues(extractMethod(req), req.URL.Path, extractIP(req), salt)
}

func (a *Authorizer) buildPayloadFromValues(method, path, ip, salt string) string {
	parts := make([]string, 0, len(a.cfg.Valindices)+1)
	for _, f := range a.cfg.Valindices {
		switch f {
		case validateMethod:
			parts = append(parts, strings.ToUpper(method))
		case validateScope:
			parts = append(parts, extractScope(path))
		case validatePath:
			parts = append(parts, extractPath(path))
		case validateIP:
			parts = append(parts, strings.TrimSpace(ip))
		}
	}
	if salt != "" {
		parts = append(parts, salt)
	}
	return strings.Join(parts, ":")
}

const saltAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"

func randomSalt(length int) string {
	if length <= 0 {
		return ""
	}
	b := make([]byte, length)
	for i := range length {
		num, _ := rand.Int(rand.Reader, big.NewInt(int64(len(saltAlphabet))))
		b[i] = saltAlphabet[num.Int64()]
	}
	return string(b)
}

func (a *Authorizer) computeHMAC(data string) string {
	h := hmac.New(sha256.New, a.cfg.Secret)
	h.Write([]byte(data))
	enc := base32.StdEncoding.WithPadding(base32.NoPadding)
	sum := h.Sum(nil)
	keyLen := min(max(a.cfg.KeyLen, 1), len(sum))
	return enc.EncodeToString(sum[:keyLen])
}

// GetValidants returns valid key indices.
func (a *Authorizer) GetValidants() []string {
	return a.cfg.Valindices
}

func extractMethod(req *http.Request) string {
	return strings.ToUpper(req.Method)
}

func extractScope(path string) string {
	scope := "default"
	segments := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(segments) > 0 && segments[0] != "" {
		scope = scopeCleanRE.ReplaceAllString(segments[0], "_")
	}
	return scope
}

func extractPath(path string) string {
	return strings.Trim(path, "/")
}

func extractIP(req *http.Request) string {
	if xff := req.Header.Get("X-Forwarded-For"); xff != "" {
		ips := strings.Split(xff, ",")
		return strings.TrimSpace(ips[0])
	}

	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return req.RemoteAddr
	}
	return host
}
