package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseGroupURL(t *testing.T) {
	loc, err := parseGroupURL("https://gitlab.foodtech.team/products/ai")
	if err != nil {
		t.Fatal(err)
	}
	if loc.BaseURL.String() != "https://gitlab.foodtech.team" || loc.FullPath != "products/ai" || loc.Name != "ai" {
		t.Fatalf("unexpected location: %#v", loc)
	}
}

func TestProjectRelativePath(t *testing.T) {
	got, err := projectRelativePath("products/ai", "products/ai/platform/service")
	if err != nil {
		t.Fatal(err)
	}
	if got != "platform/service" {
		t.Fatalf("got %q", got)
	}
}

func TestProjectOutsideGroup(t *testing.T) {
	if _, err := projectRelativePath("products/ai", "products/other/service"); err == nil {
		t.Fatal("expected error")
	}
}

func TestProjectsEndpointEscapesNestedGroup(t *testing.T) {
	loc, err := parseGroupURL("https://gitlab.example.com/products/ai")
	if err != nil {
		t.Fatal(err)
	}
	endpoint := projectsEndpoint(loc)
	got := endpoint.String()
	want := "https://gitlab.example.com/api/v4/groups/products%2Fai/projects"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveProtocol(t *testing.T) {
	if got := resolveProtocol("auto", "token"); got != "https" {
		t.Fatalf("auto with token: got %q", got)
	}
	if got := resolveProtocol("auto", ""); got != "ssh" {
		t.Fatalf("auto without token: got %q", got)
	}
	if got := resolveProtocol("ssh", "token"); got != "ssh" {
		t.Fatalf("explicit ssh: got %q", got)
	}
}

func TestIsDirEmpty(t *testing.T) {
	dir := t.TempDir()
	empty, err := isDirEmpty(dir)
	if err != nil || !empty {
		t.Fatalf("new temp dir: empty=%v err=%v", empty, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty, err = isDirEmpty(dir)
	if err != nil || empty {
		t.Fatalf("non-empty temp dir: empty=%v err=%v", empty, err)
	}
}
