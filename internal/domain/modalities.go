package domain

import (
	"encoding/json"
	"fmt"
)

// canonicalOrder keeps icons and stored JSON stable regardless of the order
// the admin or an upstream API supplies.
var canonicalOrder = []Modality{
	ModalityChat, ModalityEmbedding, ModalityTTS,
	ModalitySTT, ModalityImage, ModalityVideo, ModalityRerank,
}

// NormalizeModalities validates, deduplicates and sorts a modality set.
func NormalizeModalities(mods []Modality) ([]Modality, error) {
	seen := make(map[Modality]bool, len(mods))
	for _, modality := range mods {
		if !modality.Valid() {
			return nil, fmt.Errorf("domain: unknown modality %q", modality)
		}
		seen[modality] = true
	}
	out := make([]Modality, 0, len(seen))
	for _, modality := range canonicalOrder {
		if seen[modality] {
			out = append(out, modality)
		}
	}
	return out, nil
}

// EncodeModalities stores a normalized set as JSON text for the models row.
func EncodeModalities(mods []Modality) (string, error) {
	normalized, err := NormalizeModalities(mods)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(normalized)
	if err != nil {
		return "", fmt.Errorf("domain: encode modalities: %w", err)
	}
	return string(raw), nil
}

// DecodeModalities reads the stored JSON set.
func DecodeModalities(raw string) ([]Modality, error) {
	var names []Modality
	if err := json.Unmarshal([]byte(raw), &names); err != nil {
		return nil, fmt.Errorf("domain: decode modalities: %w", err)
	}
	return NormalizeModalities(names)
}
