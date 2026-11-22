package router

import (
	"errors"
	"io"
	"testing"
	"time"
)

func TestReadFirstByteTimesOutWithoutDraining(t *testing.T) {
	reader, writer := io.Pipe()
	t.Cleanup(func() {
		writer.Close()
		reader.Close()
	})

	start := time.Now()
	_, err := readFirstByte(reader, 20*time.Millisecond)
	if !errors.Is(err, errFirstByteTimeout) {
		t.Fatalf("err = %v, want errFirstByteTimeout", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("readFirstByte returned after %v", elapsed)
	}
}
