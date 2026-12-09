//go:build !windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestNativeWindowsBuildBoundary(t *testing.T) {
	for _, tc := range []struct{ target, diagnostic string }{
		{".", "build constraints exclude all Go files"},
		{"./...", "internal/loop"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			cmd := exec.Command("go", "build", tc.target)
			cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), tc.diagnostic) {
				t.Fatalf("Windows build of %s: got %v, %s; want failure mentioning %q", tc.target, err, output, tc.diagnostic)
			}
		})
	}
}
