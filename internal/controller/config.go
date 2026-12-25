package controller

import (
	"os"
	"path/filepath"
	"strings"

	"agentrelay/internal/credentials"
	"agentrelay/internal/netutil"
)

// Profile stores default connection details for the host CLI/MCP client.
type Profile struct {
	grant          string
	Server         string `json:"server"`
	DeviceID       string `json:"device_id"`
	AccessCode     string `json:"access_code"`
	AuthMode       string `json:"auth_mode,omitempty"` // "" (code) | "trusted" | "bind"
	IdentitySeed   string `json:"identity_seed,omitempty"`
	BindToken      string `json:"bind_token,omitempty"`
	ServerKey      string `json:"server_key,omitempty"`
	TLSPin         string `json:"tls_pin,omitempty"`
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
	if err := credentials.Load(path, data, &p); err != nil {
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
	return credentials.Save(path, p)
}

// ClearProfile deletes the saved profile.
func ClearProfile() error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	return credentials.Remove(path)
}

// ForRelay drops all saved pairing and trust data when the destination changes.
func (p Profile) ForRelay(server string) Profile {
	server = strings.TrimSpace(server)
	if server == "" || netutil.SameRelay(server, p.Server) {
		return p
	}
	return Profile{Server: server, ProxyMode: p.ProxyMode, ProxyURL: p.ProxyURL, LocalAddr: p.LocalAddr, TransferWindow: p.TransferWindow}
}

func MergeProfile(saved, override Profile, defaultServer string) Profile {
	if saved.Server == "" && override.Server == "" {
		override.Server = defaultServer
	}
	p := saved.ForRelay(override.Server)
	if override.DeviceID != "" {
		p.DeviceID = override.DeviceID
	}
	if override.AccessCode != "" {
		p.AccessCode = override.AccessCode
	}
	if override.ServerKey != "" {
		p.ServerKey = override.ServerKey
	}
	if override.TLSPin != "" {
		p.TLSPin = override.TLSPin
	}
	return p
}
