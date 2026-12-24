package skill

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEmbeddedContentFrontmatter(t *testing.T) {
	if !strings.HasPrefix(Content, "---\n") && !strings.HasPrefix(Content, "---\r\n") {
		t.Fatalf("embedded SKILL.md must start with YAML frontmatter")
	}
	if !strings.Contains(Content, "name: agentrelay") {
		t.Fatalf("embedded SKILL.md missing name: agentrelay")
	}
	if !strings.Contains(Content, "description:") {
		t.Fatalf("embedded SKILL.md missing description")
	}
	if !strings.Contains(Content, "remote_desktop_batch") {
		t.Fatalf("embedded SKILL.md missing desktop workflow guidance")
	}
}

func TestTargetPathResolution(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	got, err := TargetPath("")
	if err != nil {
		t.Fatalf("TargetPath default: %v", err)
	}
	want := filepath.Join(home, ".agents", "skills", Name, FileName)
	if got != want {
		t.Fatalf("default path = %q, want %q", got, want)
	}

	cases := []struct {
		in   string
		want string
	}{
		{filepath.Join(home, "custom-skills"), filepath.Join(home, "custom-skills", Name, FileName)},
		{filepath.Join(home, "custom-skills", Name), filepath.Join(home, "custom-skills", Name, FileName)},
		{filepath.Join(home, "custom-skills", Name, FileName), filepath.Join(home, "custom-skills", Name, FileName)},
		{"~/.agents/skills", filepath.Join(home, ".agents", "skills", Name, FileName)},
	}
	for _, tc := range cases {
		p, err := TargetPath(tc.in)
		if err != nil {
			t.Fatalf("TargetPath(%q): %v", tc.in, err)
		}
		if p != tc.want {
			t.Fatalf("TargetPath(%q) = %q, want %q", tc.in, p, tc.want)
		}
	}
}

func TestInstallAndInspectLifecycle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	st, err := Inspect("")
	if err != nil {
		t.Fatalf("Inspect initial: %v", err)
	}
	if st.Status != "not_installed" {
		t.Fatalf("initial status = %q, want not_installed", st.Status)
	}

	res, err := Install("", false)
	if err != nil {
		t.Fatalf("Install fresh: %v", err)
	}
	if res.Status != "installed" || res.Bytes != len(Content) {
		t.Fatalf("fresh install = %+v", res)
	}

	st, err = Inspect("")
	if err != nil || st.Status != "installed" {
		t.Fatalf("Inspect after install = %+v, err=%v", st, err)
	}

	res2, err := Install("", false)
	if err != nil {
		t.Fatalf("Install idempotent: %v", err)
	}
	if res2.Status != "unchanged" {
		t.Fatalf("second install status = %q, want unchanged", res2.Status)
	}

	// Simulate locally modified or outdated skill.
	if err := os.WriteFile(res.Path, []byte("outdated skill"), 0o644); err != nil {
		t.Fatalf("overwrite fixture: %v", err)
	}
	st, err = Inspect("")
	if err != nil || st.Status != "outdated" {
		t.Fatalf("Inspect outdated = %+v, err=%v", st, err)
	}

	if _, err := Install("", false); err == nil {
		t.Fatalf("expected error overwriting modified skill without force")
	}

	res3, err := Install("", true)
	if err != nil {
		t.Fatalf("Install force: %v", err)
	}
	if res3.Status != "updated" {
		t.Fatalf("force install status = %q, want updated", res3.Status)
	}
	data, err := os.ReadFile(res3.Path)
	if err != nil || string(data) != Content {
		t.Fatalf("final content mismatch: err=%v", err)
	}
}

func TestRunCLI(t *testing.T) {
	dir := t.TempDir()

	var out, errBuf bytes.Buffer
	if err := RunCLI([]string{"print"}, &out, &errBuf); err != nil {
		t.Fatalf("RunCLI print: %v", err)
	}
	if out.String() != Content {
		t.Fatalf("print output mismatch")
	}

	out.Reset()
	if err := RunCLI([]string{"path", "--dir", dir}, &out, &errBuf); err != nil {
		t.Fatalf("RunCLI path: %v", err)
	}
	wantPath := filepath.Join(dir, Name, FileName)
	if strings.TrimSpace(out.String()) != wantPath {
		t.Fatalf("path = %q, want %q", strings.TrimSpace(out.String()), wantPath)
	}

	out.Reset()
	if err := RunCLI([]string{"install", "--dir", dir}, &out, &errBuf); err != nil {
		t.Fatalf("RunCLI install: %v", err)
	}
	var res InstallResult
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("decode install json: %v (%s)", err, out.String())
	}
	if res.Status != "installed" || res.Path != wantPath {
		t.Fatalf("unexpected install result: %+v", res)
	}

	out.Reset()
	if err := RunCLI([]string{"status", "--dir", dir}, &out, &errBuf); err != nil {
		t.Fatalf("RunCLI status: %v", err)
	}
	var st StatusResult
	if err := json.Unmarshal(out.Bytes(), &st); err != nil {
		t.Fatalf("decode status json: %v", err)
	}
	if st.Status != "installed" {
		t.Fatalf("unexpected status: %+v", st)
	}

	if err := RunCLI([]string{"bogus"}, &out, &errBuf); err == nil {
		t.Fatalf("expected error on unknown skill subcommand")
	}
}
