package workbench

import (
	"encoding/json"
	"github.com/Lee-xeo/Claude-Cage/internal/paths"
	"testing"
)

func TestWindowsGuestPathsMatchVMSharePaths(t *testing.T) {
	previous := paths.Windows
	paths.Windows = func() bool { return true }
	t.Cleanup(func() { paths.Windows = previous })
	for _, path := range []string{`C:\Users\甲 用户\project`, "C:/Users/甲 用户/project"} {
		if got := guestPath(path); got != "/c/Users/甲 用户/project" {
			t.Fatalf("guestPath(%q) = %q", path, got)
		}
	}
}

func TestBoundaryProbeUsesGuestFilePaths(t *testing.T) {
	previous := paths.Windows
	t.Cleanup(func() { paths.Windows = previous })
	for _, tc := range []struct {
		name                                     string
		windows                                  bool
		private, shared, wantPrivate, wantShared string
	}{
		{"Windows backslashes and another drive", true, `C:\Users\甲 用户\Cage\private-probe`, `D:\项目 工作区\shared-probe`, "/c/Users/甲 用户/Cage/private-probe", "/d/项目 工作区/shared-probe"},
		{"Windows forward slashes", true, "C:/Users/user/Cage/private-probe", "C:/Users/user/work/shared-probe", "/c/Users/user/Cage/private-probe", "/c/Users/user/work/shared-probe"},
		{"POSIX", false, "/Users/user/Cage/private-probe", "/Users/user/work/shared-probe", "/Users/user/Cage/private-probe", "/Users/user/work/shared-probe"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paths.Windows = func() bool { return tc.windows }
			wire, err := json.Marshal(boundaryProbeInput(17777, "check-id", tc.private, tc.shared, "challenge"))
			if err != nil {
				t.Fatal(err)
			}
			var input struct {
				Stage     string `json:"stage"`
				Port      int    `json:"control_port"`
				Nonce     string `json:"nonce"`
				Private   string `json:"private_file"`
				Shared    string `json:"shared_file"`
				Challenge string `json:"challenge"`
			}
			if err := json.Unmarshal(wire, &input); err != nil {
				t.Fatal(err)
			}
			if input.Private != tc.wantPrivate || input.Shared != tc.wantShared {
				t.Fatalf("Linux file probe received host paths: private=%q shared=%q", input.Private, input.Shared)
			}
			if input.Stage != "boundary" || input.Port != 17777 || input.Nonce != "check-id" || input.Challenge != "challenge" {
				t.Fatalf("path conversion changed the probe identity: %+v", input)
			}
		})
	}
}

func TestWindowsUNCSessionProjectBoundary(t *testing.T) {
	previous := paths.Windows
	paths.Windows = func() bool { return true }
	t.Cleanup(func() { paths.Windows = previous })
	root := guestPath(`\\wsl.localhost\Ubuntu-24.04\home\coding`)
	const cwd = "/wsl.localhost/Ubuntu-24.04/home/coding"
	if !cliWorkspaceWithin(cwd, root) || !cliWorkspaceWithin(root+"/src", cwd) {
		t.Fatal("UNC spelling lost the session")
	}
	for _, other := range []string{cwd + "-other", cwd + "/../other", "/wsl.localhost/Ubuntu-24.04/home/Coding", ""} {
		if cliWorkspaceWithin(other, root) {
			t.Fatalf("matched another project %q", other)
		}
	}
	if got := discoveredTerminalWorktree(cwd+"/.claude/worktrees/task/src", root); got != "task" {
		t.Fatalf("lost worktree: %q", got)
	}
}

// macOS host projects are mounted below /workspace for the Linux guest, while
// the environment's own transfer folder keeps its legacy guest spelling.
func TestDarwinProjectGuestPathDiffersFromEnvironmentPath(t *testing.T) {
	oldDarwin, oldWindows := paths.Darwin, paths.Windows
	paths.Darwin = func() bool { return true }
	paths.Windows = func() bool { return false }
	t.Cleanup(func() { paths.Darwin, paths.Windows = oldDarwin, oldWindows })
	t.Setenv("HOME", "/Users/alice")
	if got, want := projectGuestPath("/Users/alice/code/app"), "/workspace/code/app"; got != want {
		t.Errorf("projectGuestPath = %q, want %q", got, want)
	}
	if got, want := projectGuestPath("/Users/alice/code/app/sub/file.txt"), "/workspace/code/app/sub/file.txt"; got != want {
		t.Errorf("projectGuestPath(file) = %q, want %q", got, want)
	}
	envDir := "/Users/alice/.claude-cage-downloads"
	if got := guestPath(envDir); got != envDir {
		t.Errorf("guestPath(environment) = %q, want legacy %q", got, envDir)
	}
}

// The profile's internal environment folder and its Downloads stay at the
// legacy host-spelled guest path; real projects still move below /workspace.
func TestWorkspaceGuestPathKeepsEnvironmentDir(t *testing.T) {
	oldDarwin, oldWindows := paths.Darwin, paths.Windows
	paths.Darwin = func() bool { return true }
	paths.Windows = func() bool { return false }
	t.Cleanup(func() { paths.Darwin, paths.Windows = oldDarwin, oldWindows })
	t.Setenv("HOME", "/Users/alice")
	s := &Server{profile: "/Users/alice/.claude-cage"}
	envDir := "/Users/alice/.claude-cage-downloads"
	if got := s.workspaceGuestPath(envDir); got != envDir {
		t.Errorf("environment workspace = %q, want legacy %q", got, envDir)
	}
	download := envDir + "/Downloads/a.bin"
	if got := s.workspaceGuestPath(download); got != download {
		t.Errorf("environment download = %q, want legacy %q", got, download)
	}
	if got, want := s.workspaceGuestPath("/Users/alice/code/app"), "/workspace/code/app"; got != want {
		t.Errorf("project workspace = %q, want %q", got, want)
	}
}
