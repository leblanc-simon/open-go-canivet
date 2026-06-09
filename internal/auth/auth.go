// Package auth regroupe les helpers de hachage MDP, génération de tokens
// crypto-secure et codes OTP utilisés par les flux login + 2FA.
package auth

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

const bcryptCost = 12

// HashPassword renvoie le hash bcrypt d'un mot de passe en clair.
func HashPassword(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// CheckPassword renvoie nil si le mot de passe correspond au hash, ou une erreur sinon.
func CheckPassword(hash, plain string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain))
}

// HashCode hash un code OTP court (numérique) en bcrypt — utilisé pour les
// codes envoyés par mail.
func HashCode(code string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(code), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// CheckCode renvoie nil si le code correspond au hash bcrypt stocké.
func CheckCode(hash, code string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(code))
}

// RandomToken génère un token random de 32 bytes (256 bits) en hex.
func RandomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// RandomNumericCode génère un code numérique de longueur n (max 10), uniformément
// distribué via crypto/rand. Utilisé pour les OTP envoyés par mail.
func RandomNumericCode(n int) (string, error) {
	if n < 1 || n > 10 {
		return "", fmt.Errorf("invalid code length: %d", n)
	}
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	var sb strings.Builder
	for i := 0; i < n; i++ {
		sb.WriteByte('0' + (b[i] % 10))
	}
	return sb.String(), nil
}

// RandomTempPassword génère un mot de passe initial human-readable (16 chars
// dans un alphabet sans ambiguïté).
func RandomTempPassword() (string, error) {
	const alphabet = "ABCDEFGHJKMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789"
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	out := make([]byte, 16)
	for i := 0; i < 16; i++ {
		out[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(out), nil
}
