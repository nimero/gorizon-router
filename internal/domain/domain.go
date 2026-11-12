// Package domain holds the Gorizon core types. The package is pure: no SQL,
// no network, no time side effects beyond comparing values it is given.
// Enum-like values are parsed once where data enters (SQLite rows, HTTP
// payloads), after that the compiler guarantees validity.
package domain

import "fmt"

// Modality is the kind of work a model performs.
type Modality string

const (
	ModalityChat      Modality = "chat"
	ModalityEmbedding Modality = "embedding"
	ModalityTTS       Modality = "tts"
	ModalitySTT       Modality = "stt"
	ModalityImage     Modality = "image"
	ModalityVideo     Modality = "video"
	ModalityRerank    Modality = "rerank"
)

var modalities = map[Modality]struct{}{
	ModalityChat:      {},
	ModalityEmbedding: {},
	ModalityTTS:       {},
	ModalitySTT:       {},
	ModalityImage:     {},
	ModalityVideo:     {},
	ModalityRerank:    {},
}

// ParseModality converts stored or wire text into a Modality, rejecting
// anything the CHECK constraint on the database side would also reject.
func ParseModality(s string) (Modality, error) {
	m := Modality(s)
	if _, ok := modalities[m]; !ok {
		return "", fmt.Errorf("domain: unknown modality %q", s)
	}
	return m, nil
}

// Valid reports whether m is one of the known modalities.
func (m Modality) Valid() bool {
	_, ok := modalities[m]
	return ok
}

// KeyStatus is the lifecycle state of an upstream provider key.
type KeyStatus string

const (
	KeyActive    KeyStatus = "active"
	KeyCooldown  KeyStatus = "cooldown"
	KeyExhausted KeyStatus = "exhausted" // dead key: 401/402, needs admin
	KeyDisabled  KeyStatus = "disabled"
)

// ParseKeyStatus converts stored text into a KeyStatus.
func ParseKeyStatus(s string) (KeyStatus, error) {
	switch KeyStatus(s) {
	case KeyActive, KeyCooldown, KeyExhausted, KeyDisabled:
		return KeyStatus(s), nil
	default:
		return "", fmt.Errorf("domain: unknown key status %q", s)
	}
}

// ResetPeriod is when a client key's budget counter resets.
type ResetPeriod string

const (
	ResetNever   ResetPeriod = "never"
	ResetDaily   ResetPeriod = "daily"
	ResetMonthly ResetPeriod = "monthly"
)

// ParseResetPeriod converts stored text into a ResetPeriod.
func ParseResetPeriod(s string) (ResetPeriod, error) {
	switch ResetPeriod(s) {
	case ResetNever, ResetDaily, ResetMonthly:
		return ResetPeriod(s), nil
	default:
		return "", fmt.Errorf("domain: unknown reset period %q", s)
	}
}
