package gui

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
	"testing"
)

func TestLoginChangeAndRollback(t *testing.T) {
	path := fmt.Sprintf(`Software\AgentRelay-Launch-Test-%d`, os.Getpid())
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, path)
	defer key.Close()
	exe := `C:\My Apps\AgentRelay.exe`
	save := func() error { return nil }
	if err := commitLoginChange(key, "test", exe, true, save); err != nil {
		t.Fatal(err)
	}
	want := `"C:\My Apps\AgentRelay.exe" gui -login`
	if val, _, err := key.GetStringValue("test"); err != nil || val != want {
		t.Fatal(val, err)
	}
	fail := func() error { return errors.New("disk full") }
	if commitLoginChange(key, "test", exe, false, fail) == nil {
		t.Fatal("save failure ignored")
	}
	if val, _, _ := key.GetStringValue("test"); val != want {
		t.Fatal("rollback failed")
	}
	if err := commitLoginChange(key, "test", exe, false, save); err != nil {
		t.Fatal(err)
	}
	if commitLoginChange(key, "test", exe, true, fail) == nil {
		t.Fatal("enable failure ignored")
	}
	if _, _, err := key.GetStringValue("test"); err != registry.ErrNotExist {
		t.Fatal(err)
	}
}
