// Package crypto encrypts and decrypts content with AES-CTR.
package crypto //nolint:revive // package name is intentional

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
)

// HashKey returns a SHA-256 hash of key.
func HashKey(key []byte) []byte {
	hash := sha256.Sum256(key)
	return hash[:]
}

// Encrypt encrypts content with AES-CTR and prepends the IV.
func Encrypt(content []byte, key []byte) ([]byte, error) {
	block, err := aes.NewCipher(HashKey(key))
	if err != nil {
		return nil, err
	}

	out := make([]byte, aes.BlockSize+len(content))
	iv := out[:aes.BlockSize]
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return nil, err
	}

	stream := cipher.NewCTR(block, iv)
	stream.XORKeyStream(out[aes.BlockSize:], content)

	return out, nil
}

// Decrypt decrypts content produced by Encrypt.
func Decrypt(ciphertext []byte, key []byte) ([]byte, error) {
	if len(ciphertext) < aes.BlockSize {
		return nil, errors.New("invalid ciphertext: too short")
	}
	iv := ciphertext[:aes.BlockSize]
	data := ciphertext[aes.BlockSize:]

	block, err := aes.NewCipher(HashKey(key))
	if err != nil {
		return nil, err
	}

	stream := cipher.NewCTR(block, iv)
	plaintext := make([]byte, len(data))
	stream.XORKeyStream(plaintext, data)

	return plaintext, nil
}
