package token

import (
	"errors"
	"os"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims represents the JWT claims for an authenticated user
type Claims struct {
	UserID         string `json:"user_id"`
	Email          string `json:"email"`
	Role           string `json:"role"`
	UniversityID   string `json:"university_id"`
	ProgramStudiID string `json:"program_studi_id"`
	jwt.RegisteredClaims
}

// secret returns the JWT signing secret from env (with a dev fallback)
func secret() []byte {
	s := os.Getenv("JWT_SECRET")
	if s == "" {
		s = "dev-secret-change-me"
	}
	return []byte(s)
}

// ttl returns the token lifetime
func ttl() time.Duration {
	// default 24h
	return 24 * time.Hour
}

// Generate creates a signed JWT for the given user details.
// It returns the token string and its expiry time.
func Generate(userID, email, role, universityID, programStudiID string) (string, time.Time, error) {
	expiresAt := time.Now().Add(ttl())

	claims := &Claims{
		UserID:         userID,
		Email:          email,
		Role:           role,
		UniversityID:   universityID,
		ProgramStudiID: programStudiID,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			Issuer:    "lms-user-service",
		},
	}

	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString(secret())
	if err != nil {
		return "", time.Time{}, err
	}

	return signed, expiresAt, nil
}

// Parse validates a token string and returns its claims.
func Parse(tokenString string) (*Claims, error) {
	claims := &Claims{}
	t, err := jwt.ParseWithClaims(tokenString, claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret(), nil
	})
	if err != nil {
		return nil, err
	}
	if !t.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}
