package cli

import (
	"testing"

	"github.com/Lee-xeo/Claude-Cage/internal/cage"
	"github.com/Lee-xeo/Claude-Cage/internal/paths"
)

// A default profile's environment folder sits below the macOS home, but it is
// a guest-local workspace and must keep its legacy host-spelled path. Only a
// real project opened below the home moves to /workspace.
func TestGuestDirKeepsEnvironmentFolderLegacy(t *testing.T) {
	oldDarwin, oldWindows := paths.Darwin, paths.Windows
	paths.Darwin = func() bool { return true }
	paths.Windows = func() bool { return false }
	t.Cleanup(func() { paths.Darwin, paths.Windows = oldDarwin, oldWindows })
	t.Setenv("HOME", "/Users/alice")
	profile := "/Users/alice/.claude-cage"
	e := &app{cageProfile: profile}
	envDir := cage.EnvironmentDir(profile)
	if envDir != "/Users/alice/.claude-cage-downloads" {
		t.Fatalf("EnvironmentDir = %q", envDir)
	}
	if got := (&start{app: e, dir: envDir}).guestDir(); got != envDir {
		t.Fatalf("environment guestDir = %q, want legacy %q", got, envDir)
	}
	if got := (&start{app: e, dir: "/Users/alice/proj"}).guestDir(); got != "/workspace/proj" {
		t.Fatalf("project guestDir = %q, want /workspace/proj", got)
	}
}
