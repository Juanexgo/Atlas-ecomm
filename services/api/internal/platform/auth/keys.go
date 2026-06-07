package auth

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"strings"
)

// LoadPrivateKey reads a PEM-encoded RSA private key (PKCS#1 or PKCS#8).
func LoadPrivateKey(path string) (*rsa.PrivateKey, error) {
	block, err := readPEM(path)
	if err != nil {
		return nil, err
	}
	return parsePrivateKeyBlock(block)
}

// LoadPrivateKeyPEM parses a PEM-encoded RSA private key from an environment value.
func LoadPrivateKeyPEM(raw string) (*rsa.PrivateKey, error) {
	block, err := decodePEM([]byte(normalizePEM(raw)), "private key")
	if err != nil {
		return nil, err
	}
	return parsePrivateKeyBlock(block)
}

func parsePrivateKeyBlock(block *pem.Block) (*rsa.PrivateKey, error) {
	if k, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k, nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	k, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA private key")
	}
	return k, nil
}

// LoadPublicKey reads a PEM-encoded RSA public key (PKIX/SPKI).
func LoadPublicKey(path string) (*rsa.PublicKey, error) {
	block, err := readPEM(path)
	if err != nil {
		return nil, err
	}
	return parsePublicKeyBlock(block)
}

// LoadPublicKeyPEM parses a PEM-encoded RSA public key from an environment value.
func LoadPublicKeyPEM(raw string) (*rsa.PublicKey, error) {
	block, err := decodePEM([]byte(normalizePEM(raw)), "public key")
	if err != nil {
		return nil, err
	}
	return parsePublicKeyBlock(block)
}

func parsePublicKeyBlock(block *pem.Block) (*rsa.PublicKey, error) {
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	k, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return nil, errors.New("not an RSA public key")
	}
	return k, nil
}

func readPEM(path string) (*pem.Block, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return decodePEM(raw, "file: "+path)
}

func decodePEM(raw []byte, label string) (*pem.Block, error) {
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, errors.New("invalid PEM: " + label)
	}
	return block, nil
}

func normalizePEM(raw string) string {
	return strings.ReplaceAll(raw, `\n`, "\n")
}
