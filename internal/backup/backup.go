// Package backup encrypts and decrypts a backup with a passphrase, using
// only the standard library: PBKDF2-SHA256 for the key, AES-256-GCM for the
// data. The file is: magic, 16-byte salt, 12-byte nonce, ciphertext.
package backup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
)

const (
	magic      = "SETHU1"
	iterations = 600_000
	saltLen    = 16
)

var ErrOpen = errors.New("wrong passphrase, or the file is not a Sethu backup or is damaged")

func gcm(passphrase string, salt []byte) (cipher.AEAD, error) {
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, iterations, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func Encrypt(w io.Writer, plain []byte, passphrase string) error {
	return EncryptInPlace(w, append(make([]byte, 0, len(plain)+16), plain...), passphrase)
}

// EncryptInPlace is Encrypt for a big backup: it overwrites plain, so only one
// copy is held.
func EncryptInPlace(w io.Writer, plain []byte, passphrase string) error {
	head := make([]byte, saltLen+12)
	if _, err := rand.Read(head); err != nil {
		return err
	}
	aead, err := gcm(passphrase, head[:saltLen])
	if err != nil {
		return err
	}
	if _, err := w.Write(append([]byte(magic), head...)); err != nil {
		return err
	}
	// Sealed into plain's own memory, so a big backup is held only once. With
	// 16 spare bytes of capacity nothing is copied at all.
	_, err = w.Write(aead.Seal(plain[:0], head[saltLen:], plain, []byte(magic)))
	return err
}

func Decrypt(data []byte, passphrase string) ([]byte, error) {
	start := len(magic) + saltLen + 12
	if len(data) < start || string(data[:len(magic)]) != magic {
		return nil, ErrOpen
	}
	aead, err := gcm(passphrase, data[len(magic):len(magic)+saltLen])
	if err != nil {
		return nil, err
	}
	plain, err := aead.Open(nil, data[len(magic)+saltLen:start], data[start:], []byte(magic))
	if err != nil {
		return nil, ErrOpen
	}
	return plain, nil
}
