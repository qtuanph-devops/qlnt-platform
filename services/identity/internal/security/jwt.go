package security

import (
	"fmt"
	"strings"
	"time"

	"github.com/qtuanph-devops/qlnt-platform/services/identity/internal/jwtutil"
)

// TokenTTL is the fixed access-token lifetime required by the contract.
const TokenTTL = 10 * time.Hour

// JWTIssuer signs HS256 access tokens with the shared claims shape.
type JWTIssuer struct {
	key []byte
	ttl time.Duration
}

// NewJWTIssuer validates the key and TTL.
func NewJWTIssuer(key []byte, ttl time.Duration) (*JWTIssuer, error) {
	if len(key) < 32 {
		return nil, fmt.Errorf("jwt key must contain at least 32 bytes, got %d", len(key))
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("jwt ttl must be positive")
	}
	keyCopy := make([]byte, len(key))
	copy(keyCopy, key)
	return &JWTIssuer{key: keyCopy, ttl: ttl}, nil
}

// Issue signs a token for subject with a ROLE_* claim.
func (i *JWTIssuer) Issue(subject, role string) (string, error) {
	claim, err := roleClaim(role)
	if err != nil {
		return "", err
	}
	return jwtutil.Generate(strings.TrimSpace(subject), claim, i.key, i.ttl)
}

func roleClaim(role string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(role)) {
	case "ADMIN", jwtutil.RoleAdmin:
		return jwtutil.RoleAdmin, nil
	case "USER", jwtutil.RoleUser:
		return jwtutil.RoleUser, nil
	default:
		return "", fmt.Errorf("unsupported role %q", role)
	}
}
