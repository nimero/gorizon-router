// Package configfile encrypts an exported configuration with a password, so the
// file can carry provider secrets between servers with different master keys.
package configfile

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"

	"golang.org/x/crypto/argon2"
)

const (
	// Format names the file, so another JSON is rejected before any work.
	Format  = "gorizon-config"
	version = 1

	// The cost is fixed in code: a file must not choose how much memory the
	// server spends on it.
	kdfTime    = 3
	kdfMemory  = 64 * 1024
	kdfThreads = 4
	saltBytes  = 16
	keyBytes   = 32
)

var (
	// ErrFormat reports a file that is not a configuration export.
	ErrFormat = errors.New("configfile: not a Gorizon configuration file")
	// ErrPassword reports a wrong password or a damaged file.
	ErrPassword = errors.New("configfile: wrong password or damaged file")
)

// File is the stored form. Everything about the configuration is inside Data.
type File struct {
	Format  string `json:"format"`
	Version int    `json:"version"`
	Salt    []byte `json:"salt"`
	Nonce   []byte `json:"nonce"`
	Data    []byte `json:"data"`
}

func header() []byte { return []byte(fmt.Sprintf("%s:%d", Format, version)) }

func aead(password string, salt []byte) (cipher.AEAD, error) {
	key := argon2.IDKey([]byte(password), salt, kdfTime, kdfMemory, kdfThreads, keyBytes)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("configfile: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// Seal encrypts plain under the password.
func Seal(password string, plain []byte) (File, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return File{}, fmt.Errorf("configfile: salt: %w", err)
	}
	gcm, err := aead(password, salt)
	if err != nil {
		return File{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return File{}, fmt.Errorf("configfile: nonce: %w", err)
	}
	return File{Format: Format, Version: version, Salt: salt, Nonce: nonce,
		Data: gcm.Seal(nil, nonce, plain, header())}, nil
}

// Open decrypts a file written by Seal.
func Open(password string, file File) ([]byte, error) {
	if file.Format != Format || file.Version != version || len(file.Salt) != saltBytes {
		return nil, ErrFormat
	}
	gcm, err := aead(password, file.Salt)
	if err != nil {
		return nil, err
	}
	if len(file.Nonce) != gcm.NonceSize() {
		return nil, ErrFormat
	}
	plain, err := gcm.Open(nil, file.Nonce, file.Data, header())
	if err != nil {
		return nil, ErrPassword
	}
	return plain, nil
}
