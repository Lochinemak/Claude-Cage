package mounts

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/Lee-xeo/Claude-Cage/internal/paths"
)

// On macOS a project below the user's home is mounted below /workspace, so a
// Linux terminal never reports /Users/... as its working directory. VM names
// keep hashing the legacy spelling and are therefore unaffected by the move.
func TestBuildMountsDarwinHomeBelowWorkspace(t *testing.T) {
	oldDarwin, oldWindows := paths.Darwin, paths.Windows
	paths.Darwin = func() bool { return true }
	paths.Windows = func() bool { return false }
	t.Cleanup(func() { paths.Darwin, paths.Windows = oldDarwin, oldWindows })
	home := t.TempDir()
	t.Setenv("HOME", home)
	proj := filepath.Join(home, "code", "app")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	mounts, _ := Build(Shares{VM: "t-00000000", Dir: proj, Writable: true, StateDir: t.TempDir(), Warn: io.Discard})
	if len(mounts) != 1 || mounts[0].Location != proj {
		t.Fatalf("mounts = %+v", mounts)
	}
	if want := "/workspace/code/app"; mounts[0].MountPoint != want {
		t.Fatalf("MountPoint = %q, want %q", mounts[0].MountPoint, want)
	}
	if paths.Guest(proj) != proj {
		t.Fatalf("legacy Guest spelling changed: %q", paths.Guest(proj))
	}
}
