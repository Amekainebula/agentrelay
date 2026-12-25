package protocol

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	// AuthModeCode is the default pairing mode using 9-digit device ID + 8-char access code.
	AuthModeCode = ""
	// AuthModeTrusted authenticates a whitelisted device directly via Ed25519 challenge-response.
	AuthModeTrusted = "trusted"
	// AuthModeBind enrolls a new trusted device using a single-use binding token + Ed25519 key proof.
	AuthModeBind = "bind"

	TrustDomainAuth = "agentrelay-trust-v1"
	TrustDomainBind = "agentrelay-bind-v1"
	TrustDomainPeer = "agentrelay-peer-v1"

	BindInvitePrefix = "AR-TRUST:"
)

// DevicePermissions defines fine-grained capabilities granted to a whitelisted peer
// or a one-time session elevation.
type DevicePermissions struct {
	ReadOnly        bool   `json:"read_only"`
	AllowFiles      bool   `json:"allow_files"`
	AllowDesktop    bool   `json:"allow_desktop"`
	DesktopViewOnly bool   `json:"desktop_view_only,omitempty"`
	AllowExec       bool   `json:"allow_exec"`
	RequireConfirm  bool   `json:"require_confirm,omitempty"` // default false => whitelisted devices connect without host confirmation
	RootDir         string `json:"root_dir,omitempty"`
}

// DefaultTrustedPermissions returns the baseline permission set granted when
// one-click trusting a connected peer: passwordless direct connect without host
// confirmation, read/write file management, remote desktop control, and no shell exec.
func DefaultTrustedPermissions() DevicePermissions {
	return NormalizePermissions(DevicePermissions{
		AllowFiles:      true,
		ReadOnly:        false,
		AllowDesktop:    true,
		DesktopViewOnly: false,
		AllowExec:       false,
		RequireConfirm:  false,
	})
}

// NormalizePermissions enforces security invariants:
// - ReadOnly disables exec and forces desktop into view-only if enabled.
// - RootDir disables exec (consistent with host directory-jail invariant).
func NormalizePermissions(p DevicePermissions) DevicePermissions {
	p.RootDir = strings.TrimSpace(p.RootDir)
	if p.ReadOnly {
		p.AllowExec = false
		if p.AllowDesktop {
			p.DesktopViewOnly = true
		}
	}
	if p.RootDir != "" {
		p.AllowExec = false
	}
	if !p.AllowDesktop {
		p.DesktopViewOnly = false
	}
	return p
}

// MergeElevation combines baseline whitelist permissions with an approved one-time elevation.
// Elevation can only expand permissions, never drop existing ones, and respects safety invariants.
func MergeElevation(base, req DevicePermissions) DevicePermissions {
	out := base
	if !req.ReadOnly {
		out.ReadOnly = false
	}
	if req.AllowFiles {
		out.AllowFiles = true
	}
	if req.AllowDesktop {
		out.AllowDesktop = true
		if !req.DesktopViewOnly && !out.ReadOnly {
			out.DesktopViewOnly = false
		}
	}
	if req.AllowExec && !out.ReadOnly {
		out.AllowExec = true
		// Unlocking exec explicitly lifts root_dir restriction for this session only.
		out.RootDir = ""
	}
	return NormalizePermissions(out)
}

// TrustedPeer represents one whitelisted controller device persisted on the host.
type TrustedPeer struct {
	KeyID       string            `json:"key_id"`
	PubKeyHex   string            `json:"pub_key_hex"`
	Name        string            `json:"name"`
	OS          string            `json:"os,omitempty"`
	Permissions DevicePermissions `json:"permissions"`
	AddedAt     string            `json:"added_at"`
	LastSeenAt  string            `json:"last_seen_at,omitempty"`
}

// TrustedKeyEntry is the public-only entry registered on the relay so whitelisted peers can direct-connect.
type TrustedKeyEntry struct {
	KeyID          string `json:"key_id"`
	PubKeyHex      string `json:"pub_key_hex"`
	RequireConfirm bool   `json:"require_confirm,omitempty"`
}

// BindTokenAuth registers a single-use binding token hash on the relay (never plaintext).
type BindTokenAuth struct {
	BindID      string `json:"bind_id"`
	TokenHash   string `json:"token_hash"` // hex(SHA256(deviceID + ":" + bindToken))
	ExpiresUnix int64  `json:"expires_unix"`
}

// BindInvite is the compact payload encoded inside an AR-TRUST:... single-use enrollment string.
type BindInvite struct {
	DeviceID string `json:"id"`
	Token    string `json:"t"`
	Server   string `json:"s,omitempty"`
	HostName string `json:"h,omitempty"`
	TLSPin   string `json:"p,omitempty"`
}

// ElevateReq requests temporary elevated permissions for the current session only.
type ElevateReq struct {
	Permissions DevicePermissions `json:"permissions"`
	Reason      string            `json:"reason,omitempty"`
}

// ElevateResp reports the host user's decision on a one-time session elevation request.
type ElevateResp struct {
	Approved    bool              `json:"approved"`
	Permissions DevicePermissions `json:"permissions"`
	Message     string            `json:"message,omitempty"`
}

// GenerateIdentitySeed creates a fresh 32-byte Ed25519 seed encoded as 64 hex characters.
func GenerateIdentitySeed() (string, error) {
	var seed [ed25519.SeedSize]byte
	if _, err := rand.Read(seed[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(seed[:]), nil
}

// IdentityFromSeedHex derives the Ed25519 private key, public key hex, and 16-char KeyID from a 64-hex seed.
func IdentityFromSeedHex(seedHex string) (priv ed25519.PrivateKey, pubHex, keyID string, err error) {
	seed, err := hex.DecodeString(strings.TrimSpace(seedHex))
	if err != nil || len(seed) != ed25519.SeedSize {
		return nil, "", "", errors.New("invalid ed25519 identity seed")
	}
	priv = ed25519.NewKeyFromSeed(seed)
	pub := priv.Public().(ed25519.PublicKey)
	pubHex = hex.EncodeToString(pub)
	keyID = KeyIDFromPubKey(pub)
	return priv, pubHex, keyID, nil
}

// KeyIDFromPubKey computes the canonical 16-hex key identifier from a 32-byte Ed25519 public key.
func KeyIDFromPubKey(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:8])
}

// KeyIDFromPubKeyHex validates a 64-hex Ed25519 public key and returns its 16-hex KeyID.
func KeyIDFromPubKeyHex(pubHex string) (string, error) {
	pub, err := hex.DecodeString(strings.TrimSpace(pubHex))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return "", errors.New("invalid ed25519 public key")
	}
	return KeyIDFromPubKey(ed25519.PublicKey(pub)), nil
}

func trustChallengeMessage(domain, deviceID, nonce string) []byte {
	return []byte(domain + "|" + NormalizeDeviceID(deviceID) + "|" + strings.TrimSpace(nonce))
}

// SignTrustChallenge signs a domain-separated pairing challenge with an Ed25519 private key.
func SignTrustChallenge(priv ed25519.PrivateKey, domain, deviceID, nonce string) string {
	sig := ed25519.Sign(priv, trustChallengeMessage(domain, deviceID, nonce))
	return hex.EncodeToString(sig)
}

// VerifyTrustChallenge verifies a hex-encoded Ed25519 signature over a domain-separated pairing challenge.
func VerifyTrustChallenge(pubHex, domain, deviceID, nonce, sigHex string) bool {
	pub, err := hex.DecodeString(strings.TrimSpace(pubHex))
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return false
	}
	sig, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(sig) != ed25519.SignatureSize {
		return false
	}
	if strings.TrimSpace(nonce) == "" || NormalizeDeviceID(deviceID) == "" {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(pub), trustChallengeMessage(domain, deviceID, nonce), sig)
}

// ComputeBindTokenHash returns hex(SHA256(deviceID + ":" + bindToken)).
func ComputeBindTokenHash(deviceID, bindToken string) string {
	sum := sha256.Sum256([]byte(NormalizeDeviceID(deviceID) + ":" + strings.TrimSpace(bindToken)))
	return hex.EncodeToString(sum[:])
}

// EncodeBindInvite encodes a single-use binding invite into a compact copyable AR-TRUST:... token.
func EncodeBindInvite(inv BindInvite) (string, error) {
	inv.DeviceID = NormalizeDeviceID(inv.DeviceID)
	inv.Token = strings.TrimSpace(inv.Token)
	inv.Server = strings.TrimSpace(inv.Server)
	inv.HostName = strings.TrimSpace(inv.HostName)
	inv.TLSPin = strings.TrimSpace(inv.TLSPin)
	if err := ValidateDeviceID(inv.DeviceID); err != nil {
		return "", err
	}
	if len(inv.Token) < 16 {
		return "", errors.New("bind token too short")
	}
	raw, err := json.Marshal(inv)
	if err != nil {
		return "", err
	}
	return BindInvitePrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

// DecodeBindInvite parses an AR-TRUST:... string (even when embedded inside pasted surrounding text).
func DecodeBindInvite(raw string) (BindInvite, error) {
	s := strings.TrimSpace(raw)
	idx := strings.Index(s, BindInvitePrefix)
	if idx < 0 {
		return BindInvite{}, errors.New("无效的绑定码格式")
	}
	payload := s[idx+len(BindInvitePrefix):]
	if end := strings.IndexAny(payload, " \t\r\n"); end >= 0 {
		payload = payload[:end]
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(payload))
	if err != nil {
		return BindInvite{}, fmt.Errorf("绑定码解码失败: %w", err)
	}
	var inv BindInvite
	if err := json.Unmarshal(b, &inv); err != nil {
		return BindInvite{}, fmt.Errorf("绑定码内容无效: %w", err)
	}
	inv.DeviceID = NormalizeDeviceID(inv.DeviceID)
	inv.Token = strings.TrimSpace(inv.Token)
	if err := ValidateDeviceID(inv.DeviceID); err != nil || len(inv.Token) < 16 {
		return BindInvite{}, errors.New("绑定码缺少有效的设备码或一次性令牌")
	}
	return inv, nil
}
