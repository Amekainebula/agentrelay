package gui

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"agentrelay/internal/protocol"
)

type recentDevice struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Relay string `json:"relay"`
}

type preferences struct {
	Theme  string         `json:"theme"`
	Recent []recentDevice `json:"recent"`
}

func prefPath() string { return filepath.Join(filepath.Dir(settingsPath()), "appearance.json") }
func readPreferences() preferences {
	var p preferences
	if data, err := os.ReadFile(prefPath()); err == nil {
		_ = json.Unmarshal(data, &p)
	}
	if p.Theme != "dark" && p.Theme != "light" {
		p.Theme = "system"
	}
	return p
}

func (a *App) savePrefsLocked(p preferences) error {
	path := prefPath()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), "prefs-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(p)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return err
	}
	a.prefs = p
	a.broadcastStateLocked()
	return nil
}

// Use a relay scope without saving the address, credentials or pairing code.
func relayScope(server string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.TrimRight(strings.TrimSpace(server), "/"))))
}
func (a *App) rememberLocked(server string, t protocol.PairOKPayload) error {
	p := a.prefs
	item := recentDevice{ID: protocol.NormalizeDeviceID(t.DeviceID), Name: t.Hostname, Relay: relayScope(server)}
	rows := []recentDevice{item}
	for _, old := range p.Recent {
		if old.ID != item.ID || old.Relay != item.Relay {
			rows = append(rows, old)
		}
		if len(rows) == 12 {
			break
		}
	}
	p.Recent = rows
	return a.savePrefsLocked(p)
}
func (a *App) uiPreferences(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	var in struct {
		Theme string
		Clear bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&in) != nil {
		w.WriteHeader(400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.prefs
	switch {
	case in.Clear:
		p.Recent = nil
	case in.Theme == "system" || in.Theme == "light" || in.Theme == "dark":
		p.Theme = in.Theme
	default:
		w.WriteHeader(400)
		return
	}
	if err := a.savePrefsLocked(p); err != nil {
		writeJSON(w, 500, map[string]string{"error": "无法保存本机偏好"})
		return
	}
	writeJSON(w, 200, map[string]string{"theme": p.Theme})
}

func (a *App) pauseTask(w http.ResponseWriter, r *http.Request) {
	if r.Method != "POST" {
		w.WriteHeader(405)
		return
	}
	var in struct {
		ID     string
		Paused bool
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&in) != nil || in.ID == "" {
		w.WriteHeader(400)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	finishPause := func(setPaused func(bool), apply func() any) {
		setPaused(in.Paused)
		payload := apply()
		a.broadcastStateLocked()
		writeJSON(w, 200, payload)
	}
	for _, e := range a.uploads {
		if e.task.ID == in.ID && e.task.Status == "uploading" && e.gate != nil {
			finishPause(e.gate.SetPaused, func() any { e.task.Paused = in.Paused; e.task.SpeedBps = 0; return e.task })
			return
		}
	}
	for _, e := range a.downloads {
		if e.task.ID == in.ID && e.task.Status == "downloading" && e.gate != nil {
			finishPause(e.gate.SetPaused, func() any { e.task.Paused = in.Paused; e.task.SpeedBps = 0; return e.task })
			return
		}
	}
	writeJSON(w, 409, map[string]string{"error": "任务已结束或尚未开始"})
}
