package procmem_test

import (
	"runtime"
	"testing"

	"gorizon-router/internal/procmem"
)

func TestResidentIsPlausible(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		t.Skip("no resident size on " + runtime.GOOS)
	}
	size, ok := procmem.Resident()
	if !ok || size < 1<<20 || size > 1<<34 {
		t.Fatalf("Resident() = %d, %v", size, ok)
	}
}
