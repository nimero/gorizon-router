package configfile_test

import (
	"bytes"
	"errors"
	"testing"

	"gorizon-router/internal/configfile"
)

func TestSealedFileNeedsThePasswordAndDetectsChanges(t *testing.T) {
	secret := []byte("sk-provider-secret")
	file, err := configfile.Seal("correct-password", secret)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	if bytes.Contains(file.Data, secret) {
		t.Fatal("the secret is readable in the file")
	}
	if got, err := configfile.Open("correct-password", file); err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := configfile.Open("wrong-password", file); !errors.Is(err, configfile.ErrPassword) {
		t.Errorf("wrong password: %v", err)
	}
	file.Data[0] ^= 1
	if _, err := configfile.Open("correct-password", file); !errors.Is(err, configfile.ErrPassword) {
		t.Errorf("changed data: %v", err)
	}
	file.Format = "other"
	if _, err := configfile.Open("correct-password", file); !errors.Is(err, configfile.ErrFormat) {
		t.Errorf("other format: %v", err)
	}
}
