package builder

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestArguments(t *testing.T) {
	got := strings.Join(arguments("img", "/a b/app", "atari", "n", []string{"--user", "501:20"}), " ")
	for _, want := range []string{"--network none", "--cap-drop ALL", "source=/a b/app,target=/workspace",
		"--user 501:20", "--entrypoint make img atari"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in %s", want, got)
		}
	}
	if strings.Contains(got, "privileged") || strings.Contains(got, "docker.sock") {
		t.Errorf("too much access: %s", got)
	}
	if strings.Contains(strings.Join(arguments("img", "d", "atari", "n", nil), " "), "--user") {
		t.Error("a user although there is none")
	}
}

func TestBadTarget(t *testing.T) {
	for _, target := range []string{"", "-f/etc/passwd", "a b", "SHELL=x", "a;b"} {
		if _, err := Run(context.Background(), "", "img", t.TempDir(), target); err == nil || !strings.Contains(err.Error(), "bad build target") {
			t.Errorf("%q: %v", target, err)
		}
	}
}

func fake(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestFind(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses shell scripts")
	}
	const image = `case "$1" in image) exit 1;; *) echo linux;; esac`
	for _, c := range []struct {
		docker, podman, asked string
		want                  Container
	}{
		{"", "", "", Container{"", NoEngine}},
		{"echo linux", "echo linux", "", Container{"docker", Ready}},
		{"echo linux", "echo linux", "podman", Container{"podman", Ready}},
		{"echo cannot connect; exit 1", "echo linux", "", Container{"podman", Ready}},
		{"echo Permission denied; exit 1", "", "", Container{"docker", Denied}},
		{"echo windows", "", "", Container{"docker", WindowsMode}},
		{"echo cannot connect; exit 1", image, "", Container{"podman", NoImage}},
	} {
		dir := t.TempDir()
		t.Setenv("PATH", dir)
		if c.docker != "" {
			fake(t, dir, "docker", c.docker)
		}
		if c.podman != "" {
			fake(t, dir, "podman", c.podman)
		}
		if got := Find(context.Background(), c.asked, "img"); got != c.want {
			t.Errorf("%+v: got %+v", c, got)
		}
	}
}
