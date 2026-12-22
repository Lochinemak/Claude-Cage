package cage

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Lee-xeo/Claude-Cage/internal/paths"
)

func TestLegacyHomeLinkOnDarwin(t *testing.T) {
	oldDarwin, oldWindows := paths.Darwin, paths.Windows
	paths.Darwin = func() bool { return true }
	paths.Windows = func() bool { return false }
	t.Cleanup(func() { paths.Darwin, paths.Windows = oldDarwin, oldWindows })
	t.Setenv("HOME", "/Users/alice")
	script := legacyHomeLink()
	for _, want := range []string{
		"if [ ! -e /Users/alice ] && [ ! -L /Users/alice ]; then",
		"sudo mkdir -p -- /Users && sudo ln -sfn /workspace -- /Users/alice",
		"! mountpoint -q -- /Users/alice && [ -z \"$(sudo find /Users/alice \\( -type f -o -type l \\) -print -quit)\" ]",
		"if sudo find /Users/alice -depth -type d -empty -delete 2>/dev/null; then sudo ln -sfn /workspace -- /Users/alice; fi",
	} {
		if !strings.Contains(script, want) {
			t.Errorf("legacyHomeLink() missing %q:\n%s", want, script)
		}
	}
	file := filepath.Join(t.TempDir(), "link.sh")
	if err := os.WriteFile(file, []byte("set -euo pipefail\n"+script), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("bash", "-n", file).CombinedOutput(); err != nil {
		t.Fatalf("bash -n: %v\n%s", err, out)
	}
	// Other hosts keep their legacy project spelling and need no link.
	paths.Darwin = func() bool { return false }
	if got := legacyHomeLink(); got != "" {
		t.Errorf("non-Darwin legacyHomeLink() = %q", got)
	}
}
