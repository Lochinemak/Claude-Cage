//go:build e2e

package vm

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lima-vm/lima/v2/pkg/instance"
)

// A macOS project is mounted below /workspace for the Linux guest. This real
// VM check confirms Lima creates that mount point and both sides see the file.
func TestProjectMountAtWorkspace(t *testing.T) {
	timeout := 20 * time.Minute
	if v := os.Getenv("AGENT_VM_E2E_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			t.Fatal(err)
		}
		timeout = d
	}
	ctx := instance.WithWatchHostAgentTimeout(context.Background(), timeout)
	l := newTestLima(t)
	home := t.TempDir()
	proj := filepath.Join(home, "code", "app")
	if err := os.MkdirAll(proj, 0o755); err != nil {
		t.Fatal(err)
	}
	const guestPath = "/workspace/code/app"
	off := false
	mounts := []Mount{{Location: proj, MountPoint: guestPath, Writable: true,
		SSHFS: &SSHFS{SFTPDriver: "builtin", Cache: &off}}}
	rev := ReverseSSHFS
	name := "agent-vm-e2e-00000000"
	if err := l.Create(ctx, name, "template:debian-13", Settings{CPUs: 1, MemoryGiB: 2, DiskGiB: 10, Mounts: &mounts, MountType: &rev, NoContainerd: true}, io.Discard); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Delete(context.Background(), name) })
	var log bytes.Buffer
	start := time.Now()
	if err := l.Start(ctx, name, &log); err != nil {
		t.Fatalf("start: %v\n%s", err, log.String())
	}
	t.Logf("booted in %v", time.Since(start).Round(time.Second))
	var out bytes.Buffer
	code, err := l.Shell(ctx, name, ShellOpts{Workdir: guestPath, Args: []string{"sh", "-c", `pwd -P; echo from-workspace > from-vm; hostname; uname -m`}, Stdout: &out, Stderr: &out})
	if err != nil || code != 0 {
		t.Fatalf("shell: code=%d err=%v out=%s", code, err, out.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) < 3 || lines[0] != guestPath || lines[1] == "" || lines[2] != "aarch64" {
		t.Fatalf("guest output = %q", out.String())
	}
	if b, err := os.ReadFile(filepath.Join(proj, "from-vm")); err != nil || string(b) != "from-workspace\n" {
		t.Fatalf("host view: %q %v", b, err)
	}
	if b, err := os.ReadFile(filepath.Join(home, "code", "app", "from-vm")); err != nil || string(b) != "from-workspace\n" {
		t.Fatalf("host mapped view: %q %v", b, err)
	}
}
