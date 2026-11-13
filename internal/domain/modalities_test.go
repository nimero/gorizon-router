package domain_test

import (
	"reflect"
	"testing"

	"gorizon-router/internal/domain"
)

func TestNormalizeModalitiesDeduplicatesAndOrders(t *testing.T) {
	got, err := domain.NormalizeModalities([]domain.Modality{
		domain.ModalityImage, domain.ModalityChat, domain.ModalityImage, domain.ModalityEmbedding,
	})
	if err != nil {
		t.Fatalf("NormalizeModalities: %v", err)
	}
	want := []domain.Modality{domain.ModalityChat, domain.ModalityEmbedding, domain.ModalityImage}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("modalities = %v, want %v", got, want)
	}
	if _, err := domain.NormalizeModalities([]domain.Modality{"unknown"}); err == nil {
		t.Error("unknown modality was accepted")
	}
}

func TestModalitiesJSONRoundTrip(t *testing.T) {
	raw, err := domain.EncodeModalities([]domain.Modality{domain.ModalityImage, domain.ModalityChat})
	if err != nil {
		t.Fatalf("EncodeModalities: %v", err)
	}
	if raw != `["chat","image"]` {
		t.Errorf("encoded = %s", raw)
	}
	got, err := domain.DecodeModalities(raw)
	if err != nil {
		t.Fatalf("DecodeModalities: %v", err)
	}
	want := []domain.Modality{domain.ModalityChat, domain.ModalityImage}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("decoded = %v, want %v", got, want)
	}
}
