package skill

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	// Name is the canonical skill directory and frontmatter name.
	Name = "agentrelay"
	// FileName is the standard Agent Skill entry filename.
	FileName = "SKILL.md"
)

// Content holds the embedded AgentRelay SKILL.md bundled into the single binary.
//
//go:embed SKILL.md
var Content string

// StatusResult reports whether the embedded skill is installed at Path.
type StatusResult struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Status  string `json:"status"` // "not_installed" | "installed" | "outdated"
	Bytes   int    `json:"bytes"`
	Content string `json:"content,omitempty"`
}

// InstallResult describes the outcome of installing the embedded skill.
type InstallResult struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Status string `json:"status"` // "installed" | "updated" | "unchanged"
	Bytes  int    `json:"bytes"`
}

// TargetPath resolves the destination SKILL.md path.
// When skillsDir is empty, it defaults to ~/.agents/skills/agentrelay/SKILL.md.
// When skillsDir points to a skills root (e.g. ~/.agents/skills or .agents/skills),
// it appends agentrelay/SKILL.md; if it already ends with agentrelay or SKILL.md,
// it avoids duplicating those segments.
func TargetPath(skillsDir string) (string, error) {
	dir := strings.TrimSpace(skillsDir)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		return filepath.Join(home, ".agents", "skills", Name, FileName), nil
	}

	if dir == "~" || strings.HasPrefix(dir, "~/") || strings.HasPrefix(dir, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		if dir == "~" {
			dir = home
		} else {
			dir = filepath.Join(home, dir[2:])
		}
	}

	clean := filepath.Clean(dir)
	base := filepath.Base(clean)
	switch {
	case strings.EqualFold(base, FileName):
		return clean, nil
	case strings.EqualFold(base, Name):
		return filepath.Join(clean, FileName), nil
	default:
		return filepath.Join(clean, Name, FileName), nil
	}
}

// Inspect checks whether the target SKILL.md exists and matches the embedded version.
func Inspect(skillsDir string) (StatusResult, error) {
	target, err := TargetPath(skillsDir)
	if err != nil {
		return StatusResult{}, err
	}
	res := StatusResult{
		Name:  Name,
		Path:  target,
		Bytes: len(Content),
	}
	existing, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			res.Status = "not_installed"
			return res, nil
		}
		return StatusResult{}, fmt.Errorf("read %s: %w", target, err)
	}
	if bytes.Equal(existing, []byte(Content)) {
		res.Status = "installed"
	} else {
		res.Status = "outdated"
	}
	return res, nil
}

// Install writes the embedded SKILL.md to the resolved target path.
// If a different file already exists at the target path, force must be true to overwrite it.
func Install(skillsDir string, force bool) (InstallResult, error) {
	target, err := TargetPath(skillsDir)
	if err != nil {
		return InstallResult{}, err
	}
	want := []byte(Content)
	existed := false

	existing, err := os.ReadFile(target)
	if err == nil {
		existed = true
		if bytes.Equal(existing, want) {
			return InstallResult{
				Name:   Name,
				Path:   target,
				Status: "unchanged",
				Bytes:  len(want),
			}, nil
		}
		if !force {
			return InstallResult{}, fmt.Errorf("skill already exists at %s with different content (re-run with --force to overwrite)", target)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return InstallResult{}, fmt.Errorf("read %s: %w", target, err)
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create skill directory: %w", err)
	}
	if err := os.WriteFile(target, want, 0o644); err != nil {
		return InstallResult{}, fmt.Errorf("write %s: %w", target, err)
	}

	status := "installed"
	if existed {
		status = "updated"
	}
	return InstallResult{
		Name:   Name,
		Path:   target,
		Status: status,
		Bytes:  len(want),
	}, nil
}

// RunCLI executes the `skill` subcommand (install | print | status | path).
func RunCLI(args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		printCLIUsage(stdout)
		return nil
	}
	sub := args[0]
	rest := args[1:]

	switch sub {
	case "install":
		fs := flag.NewFlagSet("skill install", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dir := fs.String("dir", "", "skills directory (default ~/.agents/skills)")
		force := fs.Bool("force", false, "overwrite existing modified SKILL.md")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		res, err := Install(*dir, *force)
		if err != nil {
			return err
		}
		return writeJSON(stdout, res)
	case "print":
		_, err := io.WriteString(stdout, Content)
		return err
	case "status":
		fs := flag.NewFlagSet("skill status", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dir := fs.String("dir", "", "skills directory (default ~/.agents/skills)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		res, err := Inspect(*dir)
		if err != nil {
			return err
		}
		return writeJSON(stdout, res)
	case "path":
		fs := flag.NewFlagSet("skill path", flag.ContinueOnError)
		fs.SetOutput(stderr)
		dir := fs.String("dir", "", "skills directory (default ~/.agents/skills)")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		p, err := TargetPath(*dir)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, p)
		return err
	case "-h", "--help", "help":
		printCLIUsage(stdout)
		return nil
	default:
		printCLIUsage(stderr)
		return fmt.Errorf("unknown skill subcommand: %s", sub)
	}
}

func writeJSON(w io.Writer, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(b))
	return err
}

func printCLIUsage(w io.Writer) {
	_, _ = io.WriteString(w, `AgentRelay embedded AI Skill (SKILL.md)

Usage:
  skill install [--dir DIR] [--force]   Install embedded SKILL.md (default ~/.agents/skills/agentrelay/SKILL.md)
  skill print                           Print embedded SKILL.md to stdout
  skill status  [--dir DIR]             Check installation status as JSON
  skill path    [--dir DIR]             Print resolved target SKILL.md path
`)
}
