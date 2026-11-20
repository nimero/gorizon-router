package router

import (
	"encoding/json"
	"testing"

	"gorizon-router/internal/domain"
)

func TestOpenCodeModalitiesKeepVision(t *testing.T) {
	raw := json.RawMessage(`{"input":["text","image/jpeg","image/png","image/gif","image/webp"],"output":["text"]}`)
	_, inputs, outputs := decodeModalitiesField(raw)

	set := map[domain.Modality]bool{}
	addIOModalities(set, inputs, outputs)

	if !set[domain.ModalityChat] || !set[domain.ModalityImage] {
		t.Fatalf("modalities = %v, want chat and image", set)
	}
}

func TestAudioMIMETypeMapsToSpeech(t *testing.T) {
	set := map[domain.Modality]bool{}
	addIOModalities(set, []string{"audio/wav"}, []string{"text"})

	if !set[domain.ModalitySTT] {
		t.Fatalf("modalities = %v, want stt", set)
	}
}
