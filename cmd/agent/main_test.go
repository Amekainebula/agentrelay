package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafeDefaultsAndExplicitConfig(t *testing.T) {
	files, confirm := safeDefaults(fileConfig{}, false, false, false, false)
	if !files || !confirm {
		t.Fatal("unsafe defaults")
	}
	files, confirm = safeDefaults(fileConfig{}, false, false, true, true)
	if files || confirm {
		t.Fatal("explicit opt-in ignored")
	}
	files, confirm = safeDefaults(fileConfig{RequireConfirm: true, FilesOnly: true}, false, false, true, true)
	if !files || !confirm {
		t.Fatal("host restrictions ignored")
	}
	path := filepath.Join(t.TempDir(), "agent.json")
	if _, err := loadFileConfig(path); err == nil {
		t.Fatal("missing config accepted")
	}
	for _, v := range []string{"null", "{"} {
		if err := os.WriteFile(path, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := loadFileConfig(path); err == nil {
			t.Fatal("invalid config accepted")
		}
	}
}
