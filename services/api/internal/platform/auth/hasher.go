package auth

import "golang.org/x/crypto/bcrypt"

// BcryptHasher implements domain.Hasher. cost is the bcrypt work factor.
type BcryptHasher struct{ cost int }

func NewBcryptHasher() BcryptHasher { return BcryptHasher{cost: bcrypt.DefaultCost} }

func (h BcryptHasher) Hash(plaintext string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(plaintext), h.cost)
	return string(b), err
}

func (h BcryptHasher) Compare(hash, plaintext string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plaintext)) == nil
}
