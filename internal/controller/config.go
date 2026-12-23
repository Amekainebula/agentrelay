package controller

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Profile stores default connection details for the host CLI/MCP client.
type Profile struct {
	Server         string `json:"server"`
	DeviceID       string `json:"device_id"`
	AccessCode     string `json:"access_code"`
	ServerKey      string `json:"server_key,omitempty"`
	InsecureTLS    bool   `json:"insecure_tls,omitempty"`
	ClientName     string `json:"client_name,omitempty"`
	ProxyMode      string `json:"proxy_mode,omitempty"`
	ProxyURL       string `json:"proxy_url,omitempty"`
	LocalAddr      string `json:"local_addr,omitempty"`
	TransferWindow int    `json:"transfer_window,omitempty"`
}

// ConfigPath returns ~/.agentrelay/config.json.
func ConfigPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".agentrelay", "config.json"), nil
}

// LoadProfile reads the saved profile, returning empty Profile if not found.
func LoadProfile() (Profile, error) {
	path, err := ConfigPath()
	if err != nil {
		return Profile{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Profile{}, nil
		}
		return Profile{}, err
	}
	var p Profile
	if err := json.Unmarshal(data, &p); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// SaveProfile persists the profile with user-only permissions where supported.
func SaveProfile(p Profile) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// ClearProfile deletes the saved profile.
func ClearProfile() error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
