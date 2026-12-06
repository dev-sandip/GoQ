package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"

	"golang.org/x/crypto/argon2"
)

const (
	passwordVersion = 1
	saltSize        = 16
	keySize         = 32
)

func (s *Service) hashPassword(ctx context.Context, password string) ([]byte, error) {
	hash := make([]byte, 1+saltSize+keySize)
	hash[0] = passwordVersion
	salt := hash[1 : 1+saltSize]
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key, err := s.passwordKey(ctx, password, salt)
	if err != nil {
		return nil, err
	}
	copy(hash[1+saltSize:], key)
	return hash, nil
}

func (s *Service) verifyPassword(ctx context.Context, password string, hash []byte) (bool, error) {
	validHash := len(hash) == 1+saltSize+keySize && hash[0] == passwordVersion
	if !validHash {
		// Unknown accounts do the same password work as existing accounts.
		hash = make([]byte, 1+saltSize+keySize)
	}
	key, err := s.passwordKey(ctx, password, hash[1:1+saltSize])
	if err != nil {
		return false, err
	}
	return subtle.ConstantTimeCompare(key, hash[1+saltSize:]) == 1 && validHash, nil
}

func (s *Service) passwordKey(ctx context.Context, password string, salt []byte) ([]byte, error) {
	// Bound concurrent memory-hard operations on this server.
	select {
	case s.hashSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.hashSlots }()
	return argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, keySize), nil
}
