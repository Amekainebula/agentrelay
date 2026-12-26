package gui

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentrelay/internal/controller"
	"agentrelay/internal/credentials"
	"agentrelay/internal/protocol"
)

type identityRecord struct {
	Server       string `json:"server"` // fixed DPAPI entropy scope
	IdentitySeed string `json:"identity_seed"`
}

// SavedTrustedHost stores non-secret host metadata for 1-tap Ed25519 direct connect (never stores access codes).
type SavedTrustedHost struct {
	InstanceID string `json:"instance_id,omitempty"`
	DeviceID   string `json:"device_id"`
	Hostname   string `json:"hostname"`
	OS         string `json:"os,omitempty"`
	Server     string `json:"server"`
	TLSPin     string `json:"tls_pin,omitempty"`
	AddedAt    string `json:"added_at"`
}

func identityPath() string {
	return filepath.Join(filepath.Dir(settingsPath()), "identity.json")
}

func trustedPeersPath() string {
	return filepath.Join(filepath.Dir(settingsPath()), "trusted_peers.json")
}

func trustedHostsPath() string {
	return filepath.Join(filepath.Dir(settingsPath()), "trusted_hosts.json")
}

func hostDeviceIDPath() string {
	return filepath.Join(filepath.Dir(settingsPath()), "device_id")
}

func loadHostDeviceID() string {
	data, err := os.ReadFile(hostDeviceIDPath())
	if err != nil {
		return ""
	}
	id := protocol.NormalizeDeviceID(string(data))
	if len(id) != 9 {
		return ""
	}
	return id
}

func saveHostDeviceID(id string) {
	id = protocol.NormalizeDeviceID(id)
	if len(id) != 9 {
		return
	}
	p := hostDeviceIDPath()
	_ = os.MkdirAll(filepath.Dir(p), 0o700)
	_ = os.WriteFile(p, []byte(id+"\n"), 0o600)
}

func loadOrCreateIdentitySeed() (seedHex, keyID string) {
	path := identityPath()
	if data, err := os.ReadFile(path); err == nil {
		var rec identityRecord
		if err := credentials.Load(path, data, &rec); err == nil && rec.IdentitySeed != "" {
			if _, _, kid, kerr := protocol.IdentityFromSeedHex(rec.IdentitySeed); kerr == nil {
				return rec.IdentitySeed, kid
			}
		}
	}
	fresh, err := protocol.GenerateIdentitySeed()
	if err != nil {
		return "", ""
	}
	_, _, kid, err := protocol.IdentityFromSeedHex(fresh)
	if err != nil {
		return "", ""
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	_ = credentials.Save(path, identityRecord{
		Server:       "agentrelay-identity-v1",
		IdentitySeed: fresh,
	})
	return fresh, kid
}

func loadTrustedPeers() []protocol.TrustedPeer {
	data, err := os.ReadFile(trustedPeersPath())
	if err != nil {
		return nil
	}
	var list []protocol.TrustedPeer
	if err := json.Unmarshal(data, &list); err != nil {
		return nil
	}
	out := make([]protocol.TrustedPeer, 0, len(list))
	for _, p := range list {
		pub := strings.ToLower(strings.TrimSpace(p.PubKeyHex))
		if kid, err := protocol.KeyIDFromPubKeyHex(pub); err == nil {
			p.KeyID = kid
			p.PubKeyHex = pub
			p.Permissions = protocol.NormalizePermissions(p.Permissions)
			out = append(out, p)
		}
	}
	return out
}

func saveTrustedPeers(list []protocol.TrustedPeer) error {
	path := trustedPeersPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".trusted-peers-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	_ = os.Chmod(f.Name(), 0o600)
	return os.Rename(f.Name(), path)
}

func loadTrustedHosts() []SavedTrustedHost {
	data, err := os.ReadFile(trustedHostsPath())
	if err != nil {
		return nil
	}
	var list []SavedTrustedHost
	if err := json.Unmarshal(data, &list); err != nil {
		return nil
	}
	return list
}

func saveTrustedHosts(list []SavedTrustedHost) error {
	path := trustedHostsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".trusted-hosts-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(raw)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	_ = os.Chmod(f.Name(), 0o600)
	return os.Rename(f.Name(), path)
}

func (a *App) rememberTrustedHostLocked(h SavedTrustedHost) {
	id := protocol.NormalizeDeviceID(h.DeviceID)
	if id == "" || strings.TrimSpace(h.Server) == "" {
		return
	}
	h.DeviceID = id
	if h.AddedAt == "" {
		h.AddedAt = time.Now().Format("2006-01-02 15:04:05")
	}
	if h.InstanceID == "" {
		for _, old := range a.trustedHosts {
			if old.DeviceID == id && old.Server == h.Server {
				h.InstanceID = old.InstanceID
				break
			}
		}
	}
	out := []SavedTrustedHost{h}
	for _, old := range a.trustedHosts {
		if old.Server == h.Server && (old.DeviceID == id || (h.InstanceID != "" && old.InstanceID == h.InstanceID)) {
			if old.DeviceID != id {
				prefs := a.prefs
				prefs.Recent = nil
				for _, r := range a.prefs.Recent {
					if r.ID != old.DeviceID || r.Relay != relayScope(h.Server) {
						prefs.Recent = append(prefs.Recent, r)
					}
				}
				if len(prefs.Recent) != len(a.prefs.Recent) {
					_ = a.savePrefsLocked(prefs)
				}
			}
			continue
		}
		out = append(out, old)
		if len(out) >= 20 {
			break
		}
	}
	a.trustedHosts = out
	_ = saveTrustedHosts(out)
}

func (a *App) requireLocalPhysicalWhenPaired() error {
	a.mu.Lock()
	ag := a.agentClient
	running := a.agentRunning
	a.mu.Unlock()
	if ag != nil && running && ag.Snapshot().Paired != "" {
		return winRequireLocalPhysicalInput()
	}
	return nil
}

func (a *App) handleWhitelist(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		a.mu.Lock()
		list := append([]protocol.TrustedPeer(nil), a.trustedPeers...)
		a.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"peers": list})
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := a.requireLocalPhysicalWhenPaired(); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	var body struct {
		KeyID       string                     `json:"key_id"`
		PubKeyHex   string                     `json:"pub_key_hex"`
		Name        string                     `json:"name"`
		Permissions protocol.DevicePermissions `json:"permissions"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}

	a.mu.Lock()
	ag := a.agentClient
	running := a.agentRunning
	a.mu.Unlock()

	if ag != nil && running {
		var peer protocol.TrustedPeer
		var err error
		if strings.TrimSpace(body.PubKeyHex) != "" {
			peer, err = ag.UpsertTrustedPeer(protocol.TrustedPeer{
				PubKeyHex:   body.PubKeyHex,
				Name:        body.Name,
				Permissions: body.Permissions,
			})
		} else {
			peer, err = ag.UpdateTrustedPeerPermissions(body.KeyID, body.Name, body.Permissions)
		}
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"peer": peer, "state": a.buildState()})
		return
	}

	// Host agent stopped: update local file directly so edits take effect on next start.
	a.mu.Lock()
	defer a.mu.Unlock()
	old := append([]protocol.TrustedPeer(nil), a.trustedPeers...)
	if strings.TrimSpace(body.PubKeyHex) != "" {
		pub := strings.ToLower(strings.TrimSpace(body.PubKeyHex))
		kid, err := protocol.KeyIDFromPubKeyHex(pub)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "无效的设备公钥"})
			return
		}
		p := protocol.TrustedPeer{
			KeyID:       kid,
			PubKeyHex:   pub,
			Name:        strings.TrimSpace(body.Name),
			Permissions: protocol.NormalizePermissions(body.Permissions),
			AddedAt:     time.Now().Format("2006-01-02 15:04:05"),
		}
		if p.Name == "" {
			p.Name = "可信设备-" + kid[:6]
		}
		replaced := false
		for i := range a.trustedPeers {
			if a.trustedPeers[i].KeyID == kid {
				p.AddedAt = a.trustedPeers[i].AddedAt
				a.trustedPeers[i] = p
				replaced = true
				break
			}
		}
		if !replaced {
			a.trustedPeers = append([]protocol.TrustedPeer{p}, a.trustedPeers...)
		}
		if err := saveTrustedPeers(a.trustedPeers); err != nil {
			a.trustedPeers = old
			writeJSON(w, 500, map[string]string{"error": "白名单保存失败: " + err.Error()})
			return
		}
		a.broadcastStateLocked()
		writeJSON(w, http.StatusOK, map[string]any{"peer": p})
		return
	}

	kid := strings.ToLower(strings.TrimSpace(body.KeyID))
	for i := range a.trustedPeers {
		if a.trustedPeers[i].KeyID == kid {
			if strings.TrimSpace(body.Name) != "" {
				a.trustedPeers[i].Name = strings.TrimSpace(body.Name)
			}
			a.trustedPeers[i].Permissions = protocol.NormalizePermissions(body.Permissions)
			if err := saveTrustedPeers(a.trustedPeers); err != nil {
				a.trustedPeers = old
				writeJSON(w, 500, map[string]string{"error": "白名单保存失败: " + err.Error()})
				return
			}
			a.broadcastStateLocked()
			writeJSON(w, http.StatusOK, map[string]any{"peer": a.trustedPeers[i]})
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "白名单中未找到该设备"})
}

func (a *App) handleWhitelistRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := a.requireLocalPhysicalWhenPaired(); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	var body struct {
		KeyID string `json:"key_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil || strings.TrimSpace(body.KeyID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "缺少设备 KeyID"})
		return
	}
	a.mu.Lock()
	ag := a.agentClient
	running := a.agentRunning
	a.mu.Unlock()
	if ag != nil && running {
		if err := ag.RemoveTrustedPeer(body.KeyID); err != nil {
			writeJSON(w, 500, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, a.buildState())
		return
	}
	kid := strings.ToLower(strings.TrimSpace(body.KeyID))
	a.mu.Lock()
	out := make([]protocol.TrustedPeer, 0, len(a.trustedPeers))
	for _, p := range a.trustedPeers {
		if p.KeyID != kid {
			out = append(out, p)
		}
	}
	if err := saveTrustedPeers(out); err != nil {
		a.mu.Unlock()
		writeJSON(w, 500, map[string]string{"error": "白名单移除失败: " + err.Error()})
		return
	}
	a.trustedPeers = out
	a.broadcastStateLocked()
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleWhitelistTrustCurrent(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := a.requireLocalPhysicalWhenPaired(); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	var body struct {
		Name        string                     `json:"name"`
		UseDefault  bool                       `json:"use_default"`
		Permissions protocol.DevicePermissions `json:"permissions"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	perms := body.Permissions
	if body.UseDefault {
		perms = protocol.DefaultTrustedPermissions()
	}
	a.mu.Lock()
	ag := a.agentClient
	running := a.agentRunning
	a.mu.Unlock()
	if ag == nil || !running {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "本机被控未启动"})
		return
	}
	peer, err := ag.TrustCurrentPeer(body.Name, perms)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"peer": peer, "state": a.buildState()})
}

func (a *App) handleWhitelistBindOffer(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if err := a.requireLocalPhysicalWhenPaired(); err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		return
	}
	var body struct {
		Name        string                     `json:"name"`
		Permissions protocol.DevicePermissions `json:"permissions"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.mu.Lock()
	ag := a.agentClient
	running := a.agentRunning
	a.mu.Unlock()
	if ag == nil || !running {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先启动本机被控并等待上线"})
		return
	}
	offer, err := ag.CreateBindOffer(body.Name, body.Permissions)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, offer)
}

func (a *App) handleWhitelistBindClear(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	a.mu.Lock()
	ag := a.agentClient
	a.mu.Unlock()
	if ag != nil {
		ag.ClearBindOffers()
	}
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleElevationRespond(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Allow bool `json:"allow"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.mu.Lock()
	ag := a.agentClient
	a.mu.Unlock()
	if ag == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "本机被控未启动"})
		return
	}
	if body.Allow {
		if err := a.requireLocalPhysicalWhenPaired(); err != nil {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
			return
		}
	}
	ag.RespondElevation(body.Allow)
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleElevationRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	a.mu.Lock()
	ag := a.agentClient
	a.mu.Unlock()
	if ag != nil {
		ag.RevokeElevation()
	}
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) completeCtrlConnect(w http.ResponseWriter, r *http.Request, srv string, profile controller.Profile, saveTrustedHost bool) {
	a.mu.Lock()
	profile.IdentitySeed = a.identitySeed
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), 40*time.Second)
	defer cancel()
	await := func(wait bool) { a.mu.Lock(); a.waitingConfirm = wait; a.broadcastStateLocked(); a.mu.Unlock() }
	target, err := a.ctrlClient.ConnectWithStatus(ctx, profile, await)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	a.mu.Lock()
	a.ctrlNotice = nil
	a.ctrlInfo = protocol.SysInfoResp{ReadOnly: true, FilesOnly: true}
	a.ctrlLastID = target.DeviceID
	a.ctrlLastHost = target.Hostname
	a.ctrlScope = relayScope(srv)
	prefErr := a.rememberLocked(srv, target)
	a.mu.Unlock()

	infoCtx, icancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer icancel()
	info, infoErr := a.ctrlClient.SysInfo(infoCtx)
	if infoErr != nil {
		info.ReadOnly = true
		info.FilesOnly = true
	}
	a.mu.Lock()
	a.ctrlInfo = info
	if saveTrustedHost || info.Trusted {
		a.rememberTrustedHostLocked(SavedTrustedHost{
			InstanceID: info.HostInstanceID, DeviceID: target.DeviceID,
			Hostname: target.Hostname,
			OS:       target.OS,
			Server:   srv,
			TLSPin:   profile.TLSPin,
		})
	}
	a.mu.Unlock()
	a.startCtrlSysInfoSync(srv, profile.TLSPin)
	a.broadcastState()
	writeJSON(w, http.StatusOK, map[string]any{
		"target":       target,
		"sys_info":     info,
		"recent_saved": prefErr == nil,
	})
}

func (a *App) stopCtrlSysInfoSync() {
	a.mu.Lock()
	cancel := a.ctrlSyncCancel
	a.ctrlSyncCancel = nil
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *App) startCtrlSysInfoSync(srv, tlsPin string) {
	a.stopCtrlSysInfoSync()
	ctx, cancel := context.WithCancel(context.Background())
	a.mu.Lock()
	a.ctrlSyncCancel = cancel
	a.mu.Unlock()

	go func() {
		ticker := time.NewTicker(2500 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-a.shutdownCh:
				return
			case <-ticker.C:
				if !a.ctrlClient.Connected() {
					return
				}
				reqCtx, rcancel := context.WithTimeout(ctx, 3*time.Second)
				fresh, err := a.ctrlClient.SysInfo(reqCtx)
				rcancel()
				if err != nil {
					continue
				}
				a.mu.Lock()
				prev := a.ctrlInfo
				changed := prev.AllowFiles != fresh.AllowFiles || prev.RootDir != fresh.RootDir ||
					(prev.Permissions == nil) != (fresh.Permissions == nil) ||
					(prev.Permissions != nil && fresh.Permissions != nil && *prev.Permissions != *fresh.Permissions) ||
					prev.ReadOnly != fresh.ReadOnly ||
					prev.FilesOnly != fresh.FilesOnly ||
					prev.AllowDesktop != fresh.AllowDesktop ||
					prev.DesktopViewOnly != fresh.DesktopViewOnly ||
					prev.Elevated != fresh.Elevated ||
					prev.Trusted != fresh.Trusted
				if changed {
					a.ctrlInfo = fresh
					if prev.Elevated && !fresh.Elevated {
						a.ctrlPermEventSeq++
						a.ctrlPermEventKnd = "warn"
						a.ctrlPermEventMsg = "对方已收回本次会话临时提权，已恢复默认权限"
					} else if !prev.Trusted && fresh.Trusted {
						t := a.ctrlClient.Target()
						a.rememberTrustedHostLocked(SavedTrustedHost{
							InstanceID: fresh.HostInstanceID, DeviceID: t.DeviceID,
							Hostname: t.Hostname,
							OS:       t.OS,
							Server:   srv,
							TLSPin:   tlsPin,
						})
						a.ctrlPermEventSeq++
						a.ctrlPermEventKnd = "ok"
						a.ctrlPermEventMsg = "对方已将本机加入白名单，下次可免密直连"
					} else if !prev.Elevated && fresh.Elevated {
						// Already notified by submitCtrlElevation response.
					} else {
						a.ctrlPermEventSeq++
						a.ctrlPermEventKnd = "info"
						a.ctrlPermEventMsg = "对方已更新当前会话权限"
					}
					a.broadcastStateLocked()
				}
				a.mu.Unlock()
			}
		}
	}()
}

func (a *App) handleCtrlConnectTrusted(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		ID     string `json:"id"`
		Server string `json:"server"`
		TLSPin string `json:"tls_pin"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.mu.Lock()
	s := a.settings
	a.mu.Unlock()
	srv := strings.TrimSpace(body.Server)
	if srv == "" {
		srv = s.Server
	}
	if srv == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "请先填写中继服务器地址"})
		return
	}
	profile := s.profileFor(srv)
	profile.DeviceID = body.ID
	profile.AuthMode = protocol.AuthModeTrusted
	if strings.TrimSpace(body.TLSPin) != "" {
		profile.TLSPin = strings.TrimSpace(body.TLSPin)
	}
	a.completeCtrlConnect(w, r, srv, profile, true)
}

func (a *App) handleCtrlConnectBind(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Invite string `json:"invite"`
		Server string `json:"server"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	inv, err := protocol.DecodeBindInvite(body.Invite)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	a.mu.Lock()
	s := a.settings
	a.mu.Unlock()
	srv := strings.TrimSpace(body.Server)
	if srv == "" {
		srv = inv.Server
	}
	if srv == "" {
		srv = s.Server
	}
	if srv == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "绑定码未包含中继地址，请先在设置页配置中继"})
		return
	}
	profile := s.profileFor(srv)
	profile.DeviceID = inv.DeviceID
	profile.AuthMode = protocol.AuthModeBind
	profile.BindToken = inv.Token
	if inv.TLSPin != "" {
		profile.TLSPin = inv.TLSPin
	}
	a.completeCtrlConnect(w, r, srv, profile, true)
}

func (a *App) handleCtrlTrustedHostsRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		DeviceID string `json:"device_id"`
		Server   string `json:"server"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	id := protocol.NormalizeDeviceID(body.DeviceID)
	a.mu.Lock()
	out := a.trustedHosts[:0]
	for _, h := range a.trustedHosts {
		if h.DeviceID == id && (body.Server == "" || h.Server == body.Server) {
			continue
		}
		out = append(out, h)
	}
	a.trustedHosts = out
	_ = saveTrustedHosts(out)
	a.broadcastStateLocked()
	a.mu.Unlock()
	writeJSON(w, http.StatusOK, a.buildState())
}

func (a *App) handleCtrlElevate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	if !a.ctrlClient.Connected() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "尚未连接到目标设备"})
		return
	}
	var req protocol.ElevateReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 38*time.Second)
	defer cancel()
	resp, err := a.ctrlClient.RequestElevation(ctx, req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if resp.Approved {
		infoCtx, icancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer icancel()
		if info, ierr := a.ctrlClient.SysInfo(infoCtx); ierr == nil {
			a.mu.Lock()
			a.ctrlInfo = info
			a.mu.Unlock()
			a.broadcastState()
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"approved":    resp.Approved,
		"permissions": resp.Permissions,
		"message":     resp.Message,
		"state":       a.buildState(),
	})
}

func (a *App) handleCtrlProbeDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "method not allowed"})
		return
	}
	var body struct {
		Server    string   `json:"server"`
		DeviceIDs []string `json:"device_ids"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body)

	a.mu.Lock()
	s := a.settings
	seed := a.identitySeed
	recent := append([]recentDevice(nil), a.prefs.Recent...)
	trusted := append([]SavedTrustedHost(nil), a.trustedHosts...)
	a.mu.Unlock()

	type probeGroup struct {
		server string
		pin    string
		ids    []string
	}
	groups := make(map[string]*probeGroup)
	addID := func(srv, pin, rawID string) {
		srv = strings.TrimSpace(srv)
		id := protocol.NormalizeDeviceID(rawID)
		if srv == "" || len(id) != 9 {
			return
		}
		k := srv + "|" + strings.TrimSpace(pin)
		g := groups[k]
		if g == nil {
			g = &probeGroup{server: srv, pin: strings.TrimSpace(pin)}
			groups[k] = g
		}
		for _, old := range g.ids {
			if old == id {
				return
			}
		}
		g.ids = append(g.ids, id)
	}

	curSrv := strings.TrimSpace(body.Server)
	if curSrv == "" {
		curSrv = strings.TrimSpace(s.Server)
	}
	curScope := relayScope(curSrv)
	for _, id := range body.DeviceIDs {
		addID(curSrv, "", id)
	}
	for _, rdev := range recent {
		if curSrv != "" && (rdev.Relay == curScope || rdev.Relay == "") {
			addID(curSrv, "", rdev.ID)
		}
	}
	for _, h := range trusted {
		addID(h.Server, h.TLSPin, h.DeviceID)
	}

	result := make(map[string]protocol.ProbeDeviceStatus)
	var firstErr string
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	for _, g := range groups {
		profile := s.profileFor(g.server)
		profile.IdentitySeed = seed
		if g.pin != "" {
			profile.TLSPin = g.pin
		}
		statuses, err := controller.ProbeTrustedDevices(ctx, profile, g.ids)
		if err != nil {
			if firstErr == "" {
				firstErr = err.Error()
			}
			continue
		}
		a.mu.Lock()
		for _, st := range statuses {
			result[st.DeviceID] = st
			if st.Trusted {
				a.rememberTrustedHostLocked(SavedTrustedHost{
					DeviceID: st.DeviceID,
					Hostname: st.Hostname,
					OS:       st.OS,
					Server:   g.server,
					TLSPin:   profile.TLSPin,
				})
			}
		}
		a.mu.Unlock()
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"statuses": result,
		"error":    firstErr,
		"state":    a.buildState(),
	})
}
