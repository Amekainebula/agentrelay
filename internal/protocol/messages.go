package protocol

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"
)

const (
	// Version is the wire protocol version.
	Version = 1

	// MaxFrameBytes bounds individual WebSocket JSON messages.
	MaxFrameBytes = 2 << 20 // 2 MiB

	// DefaultChunkBytes is the legacy raw file payload chunk size for uploads/downloads.
	DefaultChunkBytes = 256 << 10 // 256 KiB

	// FastChunkBytes is used by parallel-capable agents (still fits well inside MaxFrameBytes after base64).
	FastChunkBytes = 512 << 10 // 512 KiB

	// DefaultTransferWindow is the default number of concurrent chunks in flight.
	// Keeping 1 avoids TCP bufferbloat on lossy cross-border relays; users on clean links can raise it (up to 16).
	DefaultTransferWindow = 1
	MaxTransferWindow     = 16

	// DefaultExecTimeoutSec is used when an exec request omits timeout.
	DefaultExecTimeoutSec = 30
	MaxExecTimeoutSec     = 300

	// DefaultMaxOutputBytes caps captured stdout/stderr per exec call.
	DefaultMaxOutputBytes = 1 << 20 // 1 MiB
	MaxOutputBytesLimit   = 4 << 20 // 4 MiB

	// DefaultReadLimitBytes caps read_file responses when omitted.
	DefaultReadLimitBytes = 256 << 10 // 256 KiB
	MaxReadLimitBytes     = 1 << 20   // 1 MiB

	// AccessCodeAlphabet omits ambiguous characters (0, O, 1, I, l).
	AccessCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	AccessCodeLength   = 8
)

// Message types exchanged between agent, relay, and controller.
const (
	TypeRegister      = "register"       // agent -> relay
	TypeRegistered    = "registered"     // relay -> agent
	TypeSetAuth       = "set_auth"       // agent -> relay
	TypeAuthUpdated   = "auth_updated"   // relay -> agent
	TypeKick          = "kick"           // agent -> relay (disconnect current controller)
	TypePairInit      = "pair_init"      // ctrl -> relay
	TypePairChallenge = "pair_challenge" // relay -> ctrl
	TypePairAuth      = "pair_auth"      // ctrl -> relay
	TypePairOK        = "pair_ok"        // relay -> ctrl
	TypePairConfirm   = "pair_confirm"   // relay -> agent (optional interactive approval)
	TypePairDecision  = "pair_decision"  // agent -> relay
	TypePaired        = "paired"         // relay -> agent
	TypeUnpaired      = "unpaired"       // relay -> agent/ctrl
	TypeAuthFailed    = "auth_failed"    // relay -> agent (security notice)
	TypeError         = "error"          // relay -> agent/ctrl
	TypeReq           = "req"            // ctrl -> relay -> agent
	TypeResp          = "resp"           // agent -> relay -> ctrl
	TypeCancel        = "cancel"         // ctrl -> relay -> agent
)

// Envelope is the top-level message passed over WebSocket.
// When Binary is non-empty, wsutil encodes it as a single WebSocket binary frame.
type Envelope struct {
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Action  string          `json:"action,omitempty"`
	Error   string          `json:"error,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Binary  []byte          `json:"-"`
}

// RegisterPayload is sent by an agent when connecting to /ws/agent.
type RegisterPayload struct {
	ServerKey      string `json:"server_key,omitempty"`
	DeviceID       string `json:"device_id,omitempty"`
	Hostname       string `json:"hostname"`
	OS             string `json:"os"`
	Arch           string `json:"arch"`
	RequireConfirm bool   `json:"require_confirm,omitempty"`
}

// RegisteredPayload is returned by the relay upon agent registration.
type RegisteredPayload struct {
	DeviceID     string `json:"device_id"`
	Version      int    `json:"version"`
	BinaryFrames bool   `json:"binary_frames,omitempty"`
}

// SetAuthPayload registers the SHA-256 hash of "device_id:normalized_code",
// plus optional whitelisted controller public keys and single-use binding token hashes.
type SetAuthPayload struct {
	CodeHash    string            `json:"code_hash"`
	TrustedKeys []TrustedKeyEntry `json:"trusted_keys,omitempty"`
	BindTokens  []BindTokenAuth   `json:"bind_tokens,omitempty"`
}

// PairInitPayload starts pairing from a controller.
type PairInitPayload struct {
	DeviceID   string `json:"device_id"`
	ClientName string `json:"client_name,omitempty"`
	ServerKey  string `json:"server_key,omitempty"`
	AuthMode   string `json:"auth_mode,omitempty"` // "" (code) | "trusted" | "bind"
	KeyID      string `json:"key_id,omitempty"`
	PubKeyHex  string `json:"pub_key_hex,omitempty"`
}

// PairChallengePayload returns a random one-time nonce to the controller.
type PairChallengePayload struct {
	RequireConfirm bool   `json:"require_confirm,omitempty"`
	DeviceID       string `json:"device_id"`
	Nonce          string `json:"nonce"`
	AuthMode       string `json:"auth_mode,omitempty"`
}

// PairAuthPayload proves possession of the access code, trusted Ed25519 key, or single-use bind token.
type PairAuthPayload struct {
	Proof   string `json:"proof"`
	PeerSig string `json:"peer_sig,omitempty"` // Ed25519 signature proving ownership of PubKeyHex
}

// PairOKPayload confirms pairing succeeded.
type PairOKPayload struct {
	DeviceID     string `json:"device_id"`
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	BinaryFrames bool   `json:"binary_frames,omitempty"`
	AuthMode     string `json:"auth_mode,omitempty"`
}

// PairConfirmPayload asks the agent user to confirm an incoming pairing request.
type PairConfirmPayload struct {
	AuthMode   string `json:"auth_mode,omitempty"`
	KeyID      string `json:"key_id,omitempty"`
	BindID     string `json:"bind_id,omitempty"`
	ClientName string `json:"client_name"`
	RemoteAddr string `json:"remote_addr"`
}

// PairDecisionPayload replies to PairConfirmPayload.
type PairDecisionPayload struct {
	Allow bool   `json:"allow"`
	Note  string `json:"note,omitempty"`
}

// PairedPayload notifies the agent that a controller is connected.
type PairedPayload struct {
	ClientName string `json:"client_name"`
	RemoteAddr string `json:"remote_addr"`
	AuthMode   string `json:"auth_mode,omitempty"`
	KeyID      string `json:"key_id,omitempty"`
	PubKeyHex  string `json:"pub_key_hex,omitempty"`
	Nonce      string `json:"nonce,omitempty"`
	PeerSig    string `json:"peer_sig,omitempty"`
	BindID     string `json:"bind_id,omitempty"`
}

// AuthFailedPayload notifies the agent of a failed pairing attempt.
type AuthFailedPayload struct {
	RemoteAddr string `json:"remote_addr"`
	Attempts   int    `json:"attempts"`
	Locked     bool   `json:"locked"`
}

// RPC action names handled by the target agent.
const (
	ActionSysInfo        = "sys_info"
	ActionExec           = "exec"
	ActionListDir        = "list_dir"
	ActionStatFile       = "stat_file"
	ActionReadFile       = "read_file"
	ActionEditFile       = "edit_file" // Older agents must reject conditional saves rather than overwrite.
	ActionWriteFile      = "write_file"
	ActionMkdir          = "mkdir"
	ActionDeletePath     = "delete_path"
	ActionCopyPath       = "copy_path"
	ActionMovePath       = "move_path"
	ActionUploadBegin    = "upload_begin"
	ActionUploadChunk    = "upload_chunk"
	ActionUploadCommit   = "upload_commit"
	ActionUploadAbort    = "upload_abort"
	ActionDownloadBegin  = "download_begin"
	ActionDownloadChunk  = "download_chunk"
	ActionDownloadEnd    = "download_end"
	ActionDesktopOpen    = "desktop_stream_open"
	ActionDesktopInput   = "desktop_input"
	ActionDesktopClose   = "desktop_stream_close"
	ActionDesktopPing    = "desktop_ping"
	ActionScreenList     = "screen_list"
	ActionScreenCapture  = "screen_capture"
	ActionMouseInput     = "mouse_input"
	ActionKeyboardInput  = "keyboard_input"
	ActionDesktopBatch   = "desktop_batch"
	ActionDesktopRelease = "desktop_release"
	ActionAudioPull      = "audio_pull"
	ActionElevateRequest = "elevate_request"
	ActionUITree         = "ui_tree"
)

// SysInfoResp describes the target machine environment and effective session permissions.
type SysInfoResp struct {
	FilesOnly       bool               `json:"files_only"`
	AllowDesktop    bool               `json:"allow_desktop,omitempty"`
	DesktopViewOnly bool               `json:"desktop_view_only,omitempty"`
	AllowFiles      bool               `json:"allow_files,omitempty"`
	Hostname        string             `json:"hostname"`
	OS              string             `json:"os"`
	Arch            string             `json:"arch"`
	Username        string             `json:"username"`
	HomeDir         string             `json:"home_dir"`
	Cwd             string             `json:"cwd"`
	Shell           string             `json:"shell"`
	RootDir         string             `json:"root_dir,omitempty"`
	ReadOnly        bool               `json:"read_only"`
	HostInstanceID  string             `json:"host_instance_id,omitempty"` // display history only, never used to grant trust
	HostDeviceID    string             `json:"host_device_id,omitempty"`
	AuthMode        string             `json:"auth_mode,omitempty"`
	Trusted         bool               `json:"trusted,omitempty"`
	PeerKeyID       string             `json:"peer_key_id,omitempty"`
	Elevated        bool               `json:"elevated,omitempty"`
	Permissions     *DevicePermissions `json:"permissions,omitempty"`
}

// ExecReq requests remote command execution.
type ExecReq struct {
	Command        string `json:"command"`
	Cwd            string `json:"cwd,omitempty"`
	Shell          string `json:"shell,omitempty"`
	TimeoutSec     int    `json:"timeout_sec,omitempty"`
	MaxOutputBytes int    `json:"max_output_bytes,omitempty"`
}

// ExecResp returns command output and execution metadata.
type ExecResp struct {
	Shell      string `json:"shell"`
	Cwd        string `json:"cwd"`
	Stdout     string `json:"stdout"`
	Stderr     string `json:"stderr"`
	ExitCode   int    `json:"exit_code"`
	TimedOut   bool   `json:"timed_out,omitempty"`
	Canceled   bool   `json:"canceled,omitempty"`
	Truncated  bool   `json:"truncated,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

// DirEntry describes a file or directory entry.
type DirEntry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	IsDir   bool   `json:"is_dir"`
	Size    int64  `json:"size"`
	Mode    string `json:"mode"`
	ModTime string `json:"mod_time"`
}

// ListDirReq requests directory listing.
type ListDirReq struct {
	Path string `json:"path,omitempty"`
}

// ListDirResp returns directory listing.
type ListDirResp struct {
	Path    string     `json:"path"`
	Entries []DirEntry `json:"entries"`
}

// StatReq requests file metadata.
type StatReq struct {
	Path string `json:"path"`
}

// StatResp returns file metadata.
type StatResp struct {
	Path    string `json:"path"`
	Exists  bool   `json:"exists"`
	IsDir   bool   `json:"is_dir,omitempty"`
	Size    int64  `json:"size,omitempty"`
	Mode    string `json:"mode,omitempty"`
	ModTime string `json:"mod_time,omitempty"`
}

// ReadFileReq reads a slice of a remote file.
type ReadFileReq struct {
	Path   string `json:"path"`
	Offset int64  `json:"offset,omitempty"`
	Limit  int64  `json:"limit,omitempty"`
}

// ReadFileResp returns text/binary content of a remote file slice.
type ReadFileResp struct {
	Revision  string `json:"revision,omitempty"` // only complete text reads are editable
	Path      string `json:"path"`
	Content   string `json:"content"`
	IsBinary  bool   `json:"is_binary,omitempty"`
	Offset    int64  `json:"offset"`
	BytesRead int64  `json:"bytes_read"`
	TotalSize int64  `json:"total_size"`
	EOF       bool   `json:"eof"`
}

// WriteFileReq writes or appends UTF-8 text to a remote file.
type WriteFileReq struct {
	ExpectedRevision string `json:"expected_revision,omitempty"`
	Path             string `json:"path"`
	Content          string `json:"content"`
	Append           bool   `json:"append,omitempty"`
	MkdirParents     bool   `json:"mkdir_parents,omitempty"`
}

// WriteFileResp confirms bytes written.
type WriteFileResp struct {
	Path         string `json:"path"`
	BytesWritten int64  `json:"bytes_written"`
	TotalSize    int64  `json:"total_size"`
}

// MkdirReq creates a directory.
type MkdirReq struct {
	Path string `json:"path"`
}

// MkdirResp confirms directory creation.
type MkdirResp struct {
	Path string `json:"path"`
}

// DeleteReq removes a file or directory (moves to Recycle Bin by default on Windows).
type DeleteReq struct {
	Path      string `json:"path"`
	Recursive bool   `json:"recursive,omitempty"`
	Permanent bool   `json:"permanent,omitempty"`
}

// DeleteResp confirms deletion.
type DeleteResp struct {
	Path    string `json:"path"`
	Trashed bool   `json:"trashed,omitempty"`
}

// CopyReq copies a file or directory on the target machine.
type CopyReq struct {
	Src        string `json:"src"`
	Dst        string `json:"dst"`
	Overwrite  bool   `json:"overwrite,omitempty"`
	AutoRename bool   `json:"auto_rename,omitempty"`
}

// CopyResp confirms a remote copy.
type CopyResp struct {
	Src     string `json:"src"`
	Dst     string `json:"dst"`
	IsDir   bool   `json:"is_dir,omitempty"`
	Entries int    `json:"entries,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
}

// MoveReq moves or renames a file or directory on the target machine.
type MoveReq struct {
	Src        string `json:"src"`
	Dst        string `json:"dst"`
	Overwrite  bool   `json:"overwrite,omitempty"`
	AutoRename bool   `json:"auto_rename,omitempty"`
}

// MoveResp confirms a remote move or rename.
type MoveResp struct {
	Src   string `json:"src"`
	Dst   string `json:"dst"`
	IsDir bool   `json:"is_dir,omitempty"`
}

// UploadBeginReq initializes a chunked file upload to the target.
type UploadBeginReq struct {
	ResumeID     string `json:"resume_id,omitempty"`
	Resumable    bool   `json:"resumable,omitempty"`
	Path         string `json:"path"`
	Size         int64  `json:"size"`
	SHA256       string `json:"sha256,omitempty"`
	MkdirParents bool   `json:"mkdir_parents,omitempty"`
}

// UploadBeginResp returns the upload transfer ID.
type UploadBeginResp struct {
	Offset     int64  `json:"offset,omitempty"`
	Resumable  bool   `json:"resumable,omitempty"`
	TransferID string `json:"transfer_id"`
	Path       string `json:"path"`
	ChunkSize  int    `json:"chunk_size"`
	Parallel   bool   `json:"parallel,omitempty"`
	Binary     bool   `json:"binary,omitempty"`
}

// UploadChunkReq sends one file chunk (either base64 in JSON or raw binary in Envelope.Binary).
type UploadChunkReq struct {
	TransferID string `json:"transfer_id"`
	Offset     int64  `json:"offset"`
	DataBase64 string `json:"data_b64,omitempty"`
}

// UploadChunkResp acknowledges a chunk.
type UploadChunkResp struct {
	TransferID string `json:"transfer_id"`
	Received   int64  `json:"received"`
}

// UploadCommitReq finalizes an upload and verifies SHA-256.
type UploadCommitReq struct {
	TransferID string `json:"transfer_id"`
	SHA256     string `json:"sha256,omitempty"`
}

// UploadCommitResp confirms the finalized file.
type UploadCommitResp struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// UploadAbortReq cancels an in-progress upload.
type UploadAbortReq struct {
	TransferID string `json:"transfer_id"`
}

// DownloadBeginReq starts a chunked file download from the target.
type DownloadBeginReq struct {
	WantDigest bool   `json:"want_digest,omitempty"`
	Path       string `json:"path"`
}

// DownloadBeginResp returns download metadata.
type DownloadBeginResp struct {
	SHA256     string `json:"sha256,omitempty"`
	TransferID string `json:"transfer_id"`
	Path       string `json:"path"`
	Size       int64  `json:"size"`
	ChunkSize  int    `json:"chunk_size"`
	Parallel   bool   `json:"parallel,omitempty"`
	Binary     bool   `json:"binary,omitempty"`
}

// DownloadChunkReq requests the next chunk at offset.
type DownloadChunkReq struct {
	TransferID string `json:"transfer_id"`
	Offset     int64  `json:"offset"`
	Limit      int    `json:"limit,omitempty"`
	Binary     bool   `json:"binary,omitempty"`
}

// DownloadChunkResp returns a chunk (either base64 in JSON or raw binary in Envelope.Binary).
type DownloadChunkResp struct {
	TransferID string `json:"transfer_id"`
	Offset     int64  `json:"offset"`
	DataBase64 string `json:"data_b64,omitempty"`
	EOF        bool   `json:"eof"`
	SHA256     string `json:"sha256,omitempty"`
}

// DownloadEndReq closes a download session.
type DownloadEndReq struct {
	Verified   bool   `json:"verified,omitempty"`
	TransferID string `json:"transfer_id"`
}

// MarshalPayload encodes v into json.RawMessage.
func MarshalPayload(v any) (json.RawMessage, error) {
	if v == nil {
		return nil, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return b, nil
}

// NormalizeDeviceID strips spaces and dashes from a pairing ID.
func NormalizeDeviceID(id string) string {
	var b strings.Builder
	for _, r := range id {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// FormatDeviceID formats a 9-digit pairing ID as "123 456 789".
func FormatDeviceID(id string) string {
	clean := NormalizeDeviceID(id)
	if len(clean) == 9 {
		return clean[0:3] + " " + clean[3:6] + " " + clean[6:9]
	}
	return clean
}

// NormalizeAccessCode uppercases and strips whitespace/dashes from an access code.
func NormalizeAccessCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(code)) {
		if r == ' ' || r == '-' || r == '_' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// FormatAccessCode formats an 8-char code as "ABCD-EFGH".
func FormatAccessCode(code string) string {
	clean := NormalizeAccessCode(code)
	if len(clean) == 8 {
		return clean[:4] + "-" + clean[4:]
	}
	return clean
}

// GenerateDeviceID generates a random 9-digit numeric pairing ID.
func GenerateDeviceID() (string, error) {
	var b strings.Builder
	for i := 0; i < 9; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		// Avoid leading zero so formatting stays clean.
		if i == 0 && n.Int64() == 0 {
			n = big.NewInt(1 + int64(i))
		}
		b.WriteByte('0' + byte(n.Int64()))
	}
	return b.String(), nil
}

// GenerateAccessCode generates a cryptographically random access code.
func GenerateAccessCode(length int) (string, error) {
	if length <= 0 {
		length = AccessCodeLength
	}
	alphaLen := big.NewInt(int64(len(AccessCodeAlphabet)))
	var b strings.Builder
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, alphaLen)
		if err != nil {
			return "", err
		}
		b.WriteByte(AccessCodeAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// GenerateNonce returns a random hex string of nBytes entropy.
func GenerateNonce(nBytes int) (string, error) {
	buf := make([]byte, nBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// ComputeCodeHash returns hex(SHA256(deviceID + ":" + normalizedCode)).
func ComputeCodeHash(deviceID, accessCode string) string {
	normID := NormalizeDeviceID(deviceID)
	normCode := NormalizeAccessCode(accessCode)
	sum := sha256.Sum256([]byte(normID + ":" + normCode))
	return hex.EncodeToString(sum[:])
}

// ComputeAuthProof computes HMAC-SHA256(key=codeHash, msg=nonce).
func ComputeAuthProof(codeHash, nonce string) string {
	mac := hmac.New(sha256.New, []byte(strings.ToLower(codeHash)))
	mac.Write([]byte(nonce))
	return hex.EncodeToString(mac.Sum(nil))
}

// VerifyAuthProof verifies proof in constant time.
func VerifyAuthProof(codeHash, nonce, proof string) bool {
	if codeHash == "" || nonce == "" || proof == "" {
		return false
	}
	expected := ComputeAuthProof(codeHash, nonce)
	if len(expected) != len(proof) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(strings.ToLower(proof))) == 1
}

// ValidateDeviceID checks that a pairing ID looks valid.
func ValidateDeviceID(id string) error {
	norm := NormalizeDeviceID(id)
	if len(norm) < 6 || len(norm) > 12 {
		return fmt.Errorf("invalid device id length: %d", len(norm))
	}
	return nil
}

// ScreenRect describes a screen rectangle in virtual desktop physical pixels.
type ScreenRect struct {
	Left   int `json:"left"`
	Top    int `json:"top"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// DisplayInfo describes one physical monitor on the target machine.
type DisplayInfo struct {
	ID       int        `json:"id"`
	Name     string     `json:"name"`
	Primary  bool       `json:"primary"`
	Bounds   ScreenRect `json:"bounds"`
	WorkArea ScreenRect `json:"work_area"`
	DPIScale float64    `json:"dpi_scale"`
}

// ScreenListResp returns the monitor layout and live cursor position.
type ScreenListResp struct {
	DesktopCaps []string      `json:"desktop_caps,omitempty"`
	Displays    []DisplayInfo `json:"displays"`
	VirtualRect ScreenRect    `json:"virtual_rect"`
	CursorX     int           `json:"cursor_x"`
	CursorY     int           `json:"cursor_y"`
}

// TilePatch locates one encoded dirty-region JPEG inside an incremental frame's binary buffer.
type TilePatch struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	W      int `json:"w"`
	H      int `json:"h"`
	Offset int `json:"offset"`
	Length int `json:"length"`
}

const (
	DesktopInputFIFO = "input_fifo_v1"
	DesktopTimingV1  = "timing_v1"
	DesktopCursorV1  = "cursor_v1"
)

// DesktopStream identifies an input-only stream on the paired connection.
// It grants no permission. The receiver chooses the upper bound on outstanding inputs.
type DesktopStream struct {
	StreamID  uint64 `json:"stream_id"`
	MaxWindow int    `json:"max_window,omitempty"`
}

// DesktopInput is assigned a sequence only after coalescing, starting at 1.
type DesktopInput struct {
	StreamID uint64            `json:"stream_id"`
	Seq      uint64            `json:"input_seq"`
	Mouse    *MouseInputReq    `json:"mouse,omitempty"`
	Key      *KeyboardInputReq `json:"key,omitempty"`
}

type DesktopInputAck struct {
	StreamID uint64 `json:"stream_id"`
	Seq      uint64 `json:"input_seq"`
}

// DesktopPing is echoed on the paired connection. Never compare clocks across peers.
type DesktopPing struct {
	Probe uint64 `json:"probe"`
}

// CaptureTiming contains target-local durations, including unchanged frames.
type CaptureTiming struct {
	QueueUS   int64 `json:"queue_us"`
	CaptureUS int64 `json:"capture_us"`
	EncodeUS  int64 `json:"encode_us"`
}

// ScreenCaptureReq requests a screenshot from the target machine.
type ScreenCaptureReq struct {
	DisplayID     int         `json:"display_id,omitempty"` // 0 = primary, >0 = secondary, -1 = all monitors
	Region        *ScreenRect `json:"region,omitempty"`     // optional crop region in virtual screen pixels
	MaxWidth      int         `json:"max_width,omitempty"`  // default 1280, max 2560
	Format        string      `json:"format,omitempty"`     // "jpeg" (default) or "png"
	Quality       int         `json:"quality,omitempty"`    // 30..95 (default 80)
	MaxBytes      int         `json:"max_bytes,omitempty"`  // optional per-frame byte budget for bitrate control
	DrawCursor    *bool       `json:"draw_cursor,omitempty"`
	Binary        bool        `json:"binary,omitempty"`
	PrevHash      string      `json:"prev_hash,omitempty"`      // optional previous frame hash to skip encoding unchanged frames
	Stream        bool        `json:"stream,omitempty"`         // interactive remote desktop streaming mode
	TileMode      bool        `json:"tile_mode,omitempty"`      // opt into dirty-tile incremental JPEG updates
	ForceKeyframe bool        `json:"force_keyframe,omitempty"` // force a full keyframe and reset tile baseline
}

// ScreenCaptureResp returns screenshot metadata (and base64 payload when binary frames are unavailable).
type ScreenCaptureResp struct {
	Timing        *CaptureTiming `json:"timing,omitempty"`
	MimeType      string         `json:"mime_type"`
	DisplayID     int            `json:"display_id"`
	CaptureRect   ScreenRect     `json:"capture_rect"`
	ImageWidth    int            `json:"image_width"`
	ImageHeight   int            `json:"image_height"`
	DPIScale      float64        `json:"dpi_scale"`
	CursorX       int            `json:"cursor_x"`
	CursorY       int            `json:"cursor_y"`
	CursorInImage bool           `json:"cursor_in_image"`
	CursorImageX  int            `json:"cursor_image_x"`
	CursorImageY  int            `json:"cursor_image_y"`
	Bytes         int            `json:"bytes"`
	Binary        bool           `json:"binary,omitempty"`
	DataBase64    string         `json:"data_base64,omitempty"`
	FrameHash     string         `json:"frame_hash,omitempty"`
	Unchanged     bool           `json:"unchanged,omitempty"`
	FrameID       uint64         `json:"frame_id,omitempty"`
	BaseFrameID   uint64         `json:"base_frame_id,omitempty"`
	Incremental   bool           `json:"incremental,omitempty"`
	Tiles         []TilePatch    `json:"tiles,omitempty"`
}

// MouseInputReq requests a mouse action on the target desktop.
type MouseInputReq struct {
	Op          string      `json:"op"` // move, click, down, up, drag, scroll
	X           *int        `json:"x,omitempty"`
	Y           *int        `json:"y,omitempty"`
	ToX         int         `json:"to_x,omitempty"`
	ToY         int         `json:"to_y,omitempty"`
	Button      string      `json:"button,omitempty"` // left, right, middle
	Clicks      int         `json:"clicks,omitempty"` // 1..3
	DeltaX      int         `json:"delta_x,omitempty"`
	DeltaY      int         `json:"delta_y,omitempty"`
	CoordSpace  string      `json:"coord_space,omitempty"` // image, normalized, screen
	RefWidth    int         `json:"ref_width,omitempty"`
	RefHeight   int         `json:"ref_height,omitempty"`
	DisplayID   int         `json:"display_id,omitempty"`
	CaptureRect *ScreenRect `json:"capture_rect,omitempty"`
	Steps       int         `json:"steps,omitempty"`
	Stream      bool        `json:"stream,omitempty"`
}

// MouseInputResp returns the resulting virtual desktop cursor coordinates.
type MouseInputResp struct {
	MappedX int `json:"mapped_x"`
	MappedY int `json:"mapped_y"`
	CursorX int `json:"cursor_x"`
	CursorY int `json:"cursor_y"`
}

// KeyboardInputReq requests typing text or pressing keys/shortcuts on the target desktop.
type KeyboardInputReq struct {
	Op        string   `json:"op,omitempty"` // type, press, down, up
	Text      string   `json:"text,omitempty"`
	Key       string   `json:"key,omitempty"`
	Modifiers []string `json:"modifiers,omitempty"`
	Stream    bool     `json:"stream,omitempty"`
}

// KeyboardInputResp summarizes the executed keyboard action.
type KeyboardInputResp struct {
	Op    string `json:"op"`
	Count int    `json:"count"`
}

// DesktopBatchStep represents one sequential action inside DesktopBatchReq.
type DesktopBatchStep struct {
	Type       string            `json:"type"` // mouse | keyboard | wait | focus_window
	Mouse      *MouseInputReq    `json:"mouse,omitempty"`
	Keyboard   *KeyboardInputReq `json:"keyboard,omitempty"`
	WaitMs     int               `json:"wait_ms,omitempty"`
	WindowHWND uint64            `json:"window_hwnd,omitempty"`
}

// DesktopBatchReq executes multiple desktop actions in a single RPC and optionally captures a screenshot afterward.
type DesktopBatchReq struct {
	Steps      []DesktopBatchStep `json:"steps"`
	Screenshot *ScreenCaptureReq  `json:"screenshot,omitempty"`
}

// DesktopBatchResp reports how many steps ran and optional final screenshot metadata.
type DesktopBatchResp struct {
	Completed  int                `json:"completed"`
	Total      int                `json:"total"`
	CursorX    int                `json:"cursor_x"`
	CursorY    int                `json:"cursor_y"`
	Screenshot *ScreenCaptureResp `json:"screenshot,omitempty"`
}

// AudioPullReq requests the next system audio chunk (or stops audio capture when Enable is false).
type AudioPullReq struct {
	Enable   bool `json:"enable"`
	MuteHost bool `json:"mute_host,omitempty"`
	Binary   bool `json:"binary,omitempty"`
	MaxBytes int  `json:"max_bytes,omitempty"`
}

// AudioPullResp returns PCM16 stereo audio chunk metadata (binary payload in Envelope.Binary or base64 fallback).
type AudioPullResp struct {
	SampleRate int    `json:"sample_rate"`
	Channels   int    `json:"channels"`
	Seq        uint64 `json:"seq,omitempty"`
	Silent     bool   `json:"silent,omitempty"`
	HostMuted  bool   `json:"host_muted,omitempty"`
	Mode       string `json:"mode,omitempty"`
	Bytes      int    `json:"bytes,omitempty"`
	Binary     bool   `json:"binary,omitempty"`
	DataBase64 string `json:"data_base64,omitempty"`
}

// WindowInfo describes one visible top-level window on the target machine.
type WindowInfo struct {
	HWND       uint64     `json:"hwnd"`
	Title      string     `json:"title"`
	Class      string     `json:"class,omitempty"`
	Process    string     `json:"process,omitempty"`
	Foreground bool       `json:"foreground,omitempty"`
	Minimized  bool       `json:"minimized,omitempty"`
	Bounds     ScreenRect `json:"bounds"`
}

// UIElement describes one accessible UI control on the target window.
type UIElement struct {
	ControlType  string     `json:"control_type"`
	Name         string     `json:"name,omitempty"`
	AutomationID string     `json:"automation_id,omitempty"`
	ClassName    string     `json:"class_name,omitempty"`
	Enabled      bool       `json:"enabled"`
	Bounds       ScreenRect `json:"bounds"`
	CenterX      int        `json:"center_x"`
	CenterY      int        `json:"center_y"`
	ImageX       *int       `json:"image_x,omitempty"`
	ImageY       *int       `json:"image_y,omitempty"`
	Depth        int        `json:"depth"`
}

// UITreeReq requests the visible window list and accessible UI controls of a target window.
type UITreeReq struct {
	HWND        uint64 `json:"hwnd,omitempty"`
	MaxDepth    int    `json:"max_depth,omitempty"`
	MaxElements int    `json:"max_elements,omitempty"`
	Filter      string `json:"filter,omitempty"`
}

// UITreeResp returns visible windows and accessible controls of the target window.
type UITreeResp struct {
	ForegroundHWND uint64       `json:"foreground_hwnd"`
	TargetHWND     uint64       `json:"target_hwnd"`
	TargetTitle    string       `json:"target_title,omitempty"`
	Windows        []WindowInfo `json:"windows"`
	Elements       []UIElement  `json:"elements"`
	Truncated      bool         `json:"truncated,omitempty"`
}
