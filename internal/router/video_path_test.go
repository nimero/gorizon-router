package router

import "testing"

func TestVideoStatusPathReplacesOnlyTheTaskSegment(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		taskID   string
		upstream string
		want     string
	}{
		{"short id inside the prefix", "/v1/video/vid", "vid", "up-1", "/v1/video/up-1"},
		{"id equal to the prefix word", "/v1/video/video", "video", "up-2", "/v1/video/up-2"},
		{"escaped upstream id", "/v1/video/abc", "abc", "a/b", "/v1/video/a%2Fb"},
		{"unknown id stays", "/v1/video/other", "abc", "up-3", "/v1/video/other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := videoStatusPath(tt.path, tt.taskID, tt.upstream); got != tt.want {
				t.Errorf("videoStatusPath(%q, %q, %q) = %q, want %q",
					tt.path, tt.taskID, tt.upstream, got, tt.want)
			}
		})
	}
}
