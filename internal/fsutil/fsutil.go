package fsutil

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"agentrelay/internal/protocol"
)

// Manager handles sandboxed filesystem operations and chunked transfers.
type Manager struct {
	rootDir  string
	readOnly bool

	mu        sync.Mutex
	uploads   map[string]*uploadSession
	downloads map[string]*downloadSession
}

type uploadSession struct {
	mu         sync.Mutex
	id         string
	targetPath string
	tmpFile    *os.File
	tmpPath    string
	expectedSz int64
	received   int64
	chunks     map[int64]int64
	shaHint    string
	createdAt  time.Time
}

type downloadSession struct {
	id        string
	path      string
	file      *os.File
	size      int64
	createdAt time.Time
}

// New creates a Manager. If rootDir is empty, full filesystem access is allowed.
func New(rootDir string, readOnly bool) (*Manager, error) {
	var cleanRoot string
	if strings.TrimSpace(rootDir) != "" {
		abs, err := filepath.Abs(rootDir)
		if err != nil {
			return nil, fmt.Errorf("resolve root dir: %w", err)
		}
		info, err := os.Stat(abs)
		if err != nil {
			return nil, fmt.Errorf("stat root dir: %w", err)
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("root path is not a directory: %s", abs)
		}
		if resolved, err := filepath.EvalSymlinks(abs); err == nil {
			abs = resolved
		}
		cleanRoot = filepath.Clean(abs)
	}
	return &Manager{
		rootDir:   cleanRoot,
		readOnly:  readOnly,
		uploads:   make(map[string]*uploadSession),
		downloads: make(map[string]*downloadSession),
	}, nil
}

// RootDir returns the configured sandbox root directory, or empty string.
func (m *Manager) RootDir() string { return m.rootDir }

// ReadOnly reports whether mutating operations are disabled.
func (m *Manager) ReadOnly() bool { return m.readOnly }

// DefaultCwd returns the default working directory.
func (m *Manager) DefaultCwd() string {
	if m.rootDir != "" {
		return m.rootDir
	}
	if cwd, err := os.Getwd(); err == nil {
		return cwd
	}
	return "."
}

// Resolve validates and resolves a user-supplied path against the sandbox root.
func (m *Manager) Resolve(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || p == "." {
		return m.DefaultCwd(), nil
	}

	var candidate string
	if filepath.IsAbs(p) {
		candidate = filepath.Clean(p)
	} else {
		candidate = filepath.Clean(filepath.Join(m.DefaultCwd(), p))
	}

	if m.rootDir == "" {
		return candidate, nil
	}

	// Evaluate symlinks for the deepest existing ancestor so non-existent targets stay checked.
	resolved, err := resolveWithExistingAncestor(candidate)
	if err != nil {
		return "", err
	}

	rel, err := filepath.Rel(m.rootDir, resolved)
	if err != nil {
		return "", fmt.Errorf("access denied: %q outside root %q", p, m.rootDir)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("access denied: %q escapes root %q", p, m.rootDir)
	}
	return resolved, nil
}

func resolveWithExistingAncestor(target string) (string, error) {
	target = filepath.Clean(target)
	if res, err := filepath.EvalSymlinks(target); err == nil {
		return res, nil
	}
	// Walk upward until an existing path is found.
	cur := target
	var suffix []string
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return target, nil
		}
		suffix = append([]string{filepath.Base(cur)}, suffix...)
		cur = parent
		if res, err := filepath.EvalSymlinks(cur); err == nil {
			parts := append([]string{res}, suffix...)
			return filepath.Clean(filepath.Join(parts...)), nil
		}
	}
}

// ListDir returns sorted directory entries.
func (m *Manager) ListDir(req protocol.ListDirReq) (protocol.ListDirResp, error) {
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.ListDirResp{}, err
	}
	entries, err := os.ReadDir(target)
	if err != nil {
		return protocol.ListDirResp{}, err
	}
	out := make([]protocol.DirEntry, 0, len(entries))
	for _, e := range entries {
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, protocol.DirEntry{
			Name:    e.Name(),
			Path:    filepath.Join(target, e.Name()),
			IsDir:   e.IsDir(),
			Size:    info.Size(),
			Mode:    info.Mode().String(),
			ModTime: info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return protocol.ListDirResp{
		Path:    target,
		Entries: out,
	}, nil
}

// Stat returns metadata for a file or directory.
func (m *Manager) Stat(req protocol.StatReq) (protocol.StatResp, error) {
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.StatResp{}, err
	}
	info, err := os.Stat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return protocol.StatResp{Path: target, Exists: false}, nil
		}
		return protocol.StatResp{}, err
	}
	return protocol.StatResp{
		Path:    target,
		Exists:  true,
		IsDir:   info.IsDir(),
		Size:    info.Size(),
		Mode:    info.Mode().String(),
		ModTime: info.ModTime().UTC().Format(time.RFC3339),
	}, nil
}

// ReadFile reads a slice of a file (text if valid UTF-8, otherwise base64).
func (m *Manager) ReadFile(req protocol.ReadFileReq) (protocol.ReadFileResp, error) {
	if strings.TrimSpace(req.Path) == "" {
		return protocol.ReadFileResp{}, errors.New("path is required")
	}
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.ReadFileResp{}, err
	}
	f, err := os.Open(target)
	if err != nil {
		return protocol.ReadFileResp{}, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return protocol.ReadFileResp{}, err
	}
	if info.IsDir() {
		return protocol.ReadFileResp{}, fmt.Errorf("%q is a directory", target)
	}

	offset := req.Offset
	if offset < 0 {
		offset = 0
	}
	limit := req.Limit
	if limit <= 0 {
		limit = protocol.DefaultReadLimitBytes
	}
	if limit > protocol.MaxReadLimitBytes {
		limit = protocol.MaxReadLimitBytes
	}

	if offset >= info.Size() {
		return protocol.ReadFileResp{
			Path:      target,
			Offset:    offset,
			TotalSize: info.Size(),
			EOF:       true,
		}, nil
	}

	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return protocol.ReadFileResp{}, err
	}
	buf := make([]byte, limit)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return protocol.ReadFileResp{}, err
	}
	data := buf[:n]
	isBinary := !utf8.Valid(data)
	content := string(data)
	if isBinary {
		content = base64.StdEncoding.EncodeToString(data)
	}
	eof := offset+int64(n) >= info.Size()
	return protocol.ReadFileResp{
		Path:      target,
		Content:   content,
		IsBinary:  isBinary,
		Offset:    offset,
		BytesRead: int64(n),
		TotalSize: info.Size(),
		EOF:       eof,
	}, nil
}

// WriteFile writes or appends UTF-8 content.
func (m *Manager) WriteFile(req protocol.WriteFileReq) (protocol.WriteFileResp, error) {
	if m.readOnly {
		return protocol.WriteFileResp{}, errors.New("agent is running in read-only mode")
	}
	if strings.TrimSpace(req.Path) == "" {
		return protocol.WriteFileResp{}, errors.New("path is required")
	}
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.WriteFileResp{}, err
	}
	if req.MkdirParents {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return protocol.WriteFileResp{}, err
		}
	}

	data := []byte(req.Content)
	if req.Append {
		f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return protocol.WriteFileResp{}, err
		}
		if _, err := f.Write(data); err != nil {
			_ = f.Close()
			return protocol.WriteFileResp{}, err
		}
		info, _ := f.Stat()
		_ = f.Close()
		var total int64
		if info != nil {
			total = info.Size()
		}
		return protocol.WriteFileResp{
			Path:         target,
			BytesWritten: int64(len(data)),
			TotalSize:    total,
		}, nil
	}

	// Atomic write via temp file in same directory.
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".agentrelay-write-*")
	if err != nil {
		return protocol.WriteFileResp{}, err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return protocol.WriteFileResp{}, err
	}
	if err := tmp.Close(); err != nil {
		return protocol.WriteFileResp{}, err
	}
	if err := replaceFile(tmpPath, target); err != nil {
		return protocol.WriteFileResp{}, err
	}
	cleanup = false
	return protocol.WriteFileResp{
		Path:         target,
		BytesWritten: int64(len(data)),
		TotalSize:    int64(len(data)),
	}, nil
}

// Mkdir creates a directory (including parent directories).
func (m *Manager) Mkdir(req protocol.MkdirReq) (protocol.MkdirResp, error) {
	if m.readOnly {
		return protocol.MkdirResp{}, errors.New("agent is running in read-only mode")
	}
	if strings.TrimSpace(req.Path) == "" {
		return protocol.MkdirResp{}, errors.New("path is required")
	}
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.MkdirResp{}, err
	}
	if err := os.MkdirAll(target, 0o755); err != nil {
		return protocol.MkdirResp{}, err
	}
	return protocol.MkdirResp{Path: target}, nil
}

// Delete removes a file or directory.
// On supported Windows builds, it moves targets to the Recycle Bin unless req.Permanent is true.
func (m *Manager) Delete(req protocol.DeleteReq) (protocol.DeleteResp, error) {
	if m.readOnly {
		return protocol.DeleteResp{}, errors.New("agent is running in read-only mode")
	}
	if strings.TrimSpace(req.Path) == "" {
		return protocol.DeleteResp{}, errors.New("path is required")
	}
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.DeleteResp{}, err
	}
	clean := filepath.Clean(target)
	if filepath.Dir(clean) == clean {
		return protocol.DeleteResp{}, errors.New("refusing to delete filesystem root directory")
	}
	if m.rootDir != "" && clean == m.rootDir {
		return protocol.DeleteResp{}, errors.New("refusing to delete sandbox root directory")
	}
	info, err := os.Lstat(clean)
	if err != nil {
		return protocol.DeleteResp{}, err
	}
	if info.IsDir() && !req.Recursive {
		entries, rerr := os.ReadDir(clean)
		if rerr != nil {
			return protocol.DeleteResp{}, rerr
		}
		if len(entries) > 0 {
			return protocol.DeleteResp{}, errors.New("directory is not empty (use recursive=true)")
		}
	}
	if !req.Permanent {
		trashed, terr := moveToTrash(clean)
		if terr != nil {
			return protocol.DeleteResp{}, terr
		}
		if trashed {
			return protocol.DeleteResp{Path: clean, Trashed: true}, nil
		}
	}
	if req.Recursive {
		err = os.RemoveAll(clean)
	} else {
		err = os.Remove(clean)
	}
	if err != nil {
		return protocol.DeleteResp{}, err
	}
	return protocol.DeleteResp{Path: clean, Trashed: false}, nil
}

// UploadBegin initializes a chunked binary upload.
func (m *Manager) UploadBegin(req protocol.UploadBeginReq) (protocol.UploadBeginResp, error) {
	if m.readOnly {
		return protocol.UploadBeginResp{}, errors.New("agent is running in read-only mode")
	}
	if strings.TrimSpace(req.Path) == "" {
		return protocol.UploadBeginResp{}, errors.New("path is required")
	}
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.UploadBeginResp{}, err
	}
	if req.MkdirParents {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return protocol.UploadBeginResp{}, err
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".agentrelay-upload-*")
	if err != nil {
		return protocol.UploadBeginResp{}, err
	}
	id, err := protocol.GenerateNonce(12)
	if err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return protocol.UploadBeginResp{}, err
	}
	m.mu.Lock()
	m.uploads[id] = &uploadSession{
		id:         id,
		targetPath: target,
		tmpFile:    tmp,
		tmpPath:    tmp.Name(),
		expectedSz: req.Size,
		chunks:     make(map[int64]int64),
		shaHint:    strings.ToLower(strings.TrimSpace(req.SHA256)),
		createdAt:  time.Now(),
	}
	m.mu.Unlock()

	return protocol.UploadBeginResp{
		TransferID: id,
		Path:       target,
		ChunkSize:  protocol.FastChunkBytes,
		Parallel:   true,
	}, nil
}

// UploadChunk writes one chunk (sequential or out-of-order parallel) to an active upload.
func (m *Manager) UploadChunk(req protocol.UploadChunkReq) (protocol.UploadChunkResp, error) {
	m.mu.Lock()
	sess, ok := m.uploads[req.TransferID]
	m.mu.Unlock()
	if !ok {
		return protocol.UploadChunkResp{}, fmt.Errorf("unknown upload transfer id: %s", req.TransferID)
	}
	if req.Offset < 0 {
		return protocol.UploadChunkResp{}, fmt.Errorf("invalid negative chunk offset: %d", req.Offset)
	}
	data, err := base64.StdEncoding.DecodeString(req.DataBase64)
	if err != nil {
		return protocol.UploadChunkResp{}, fmt.Errorf("decode base64 chunk: %w", err)
	}
	if _, err := sess.tmpFile.WriteAt(data, req.Offset); err != nil {
		return protocol.UploadChunkResp{}, err
	}
	sess.mu.Lock()
	if prev, seen := sess.chunks[req.Offset]; !seen {
		sess.chunks[req.Offset] = int64(len(data))
		sess.received += int64(len(data))
	} else if prev != int64(len(data)) {
		sess.mu.Unlock()
		return protocol.UploadChunkResp{}, fmt.Errorf("conflicting duplicate chunk at offset %d", req.Offset)
	}
	received := sess.received
	sess.mu.Unlock()
	return protocol.UploadChunkResp{
		TransferID: req.TransferID,
		Received:   received,
	}, nil
}

// UploadCommit verifies the checksum and atomically moves the uploaded file into place.
func (m *Manager) UploadCommit(req protocol.UploadCommitReq) (protocol.UploadCommitResp, error) {
	m.mu.Lock()
	sess, ok := m.uploads[req.TransferID]
	if ok {
		delete(m.uploads, req.TransferID)
	}
	m.mu.Unlock()
	if !ok {
		return protocol.UploadCommitResp{}, fmt.Errorf("unknown upload transfer id: %s", req.TransferID)
	}
	sess.mu.Lock()
	received := sess.received
	sess.mu.Unlock()
	if err := sess.tmpFile.Close(); err != nil {
		_ = os.Remove(sess.tmpPath)
		return protocol.UploadCommitResp{}, err
	}
	if sess.expectedSz >= 0 && received != sess.expectedSz {
		_ = os.Remove(sess.tmpPath)
		return protocol.UploadCommitResp{}, fmt.Errorf("size mismatch: got %d, expected %d", received, sess.expectedSz)
	}
	gotSHA, err := fileSHA256(sess.tmpPath)
	if err != nil {
		_ = os.Remove(sess.tmpPath)
		return protocol.UploadCommitResp{}, err
	}
	expectedSHA := strings.ToLower(strings.TrimSpace(req.SHA256))
	if expectedSHA == "" {
		expectedSHA = sess.shaHint
	}
	if expectedSHA != "" && expectedSHA != gotSHA {
		_ = os.Remove(sess.tmpPath)
		return protocol.UploadCommitResp{}, fmt.Errorf("sha256 mismatch: got %s, expected %s", gotSHA, expectedSHA)
	}
	if err := replaceFile(sess.tmpPath, sess.targetPath); err != nil {
		_ = os.Remove(sess.tmpPath)
		return protocol.UploadCommitResp{}, err
	}
	return protocol.UploadCommitResp{
		Path:   sess.targetPath,
		Size:   received,
		SHA256: gotSHA,
	}, nil
}

// UploadAbort removes an incomplete upload temp file.
func (m *Manager) UploadAbort(req protocol.UploadAbortReq) {
	m.mu.Lock()
	sess, ok := m.uploads[req.TransferID]
	if ok {
		delete(m.uploads, req.TransferID)
	}
	m.mu.Unlock()
	if ok {
		_ = sess.tmpFile.Close()
		_ = os.Remove(sess.tmpPath)
	}
}

// DownloadBegin opens a file for chunked reading.
func (m *Manager) DownloadBegin(req protocol.DownloadBeginReq) (protocol.DownloadBeginResp, error) {
	if strings.TrimSpace(req.Path) == "" {
		return protocol.DownloadBeginResp{}, errors.New("path is required")
	}
	target, err := m.Resolve(req.Path)
	if err != nil {
		return protocol.DownloadBeginResp{}, err
	}
	f, err := os.Open(target)
	if err != nil {
		return protocol.DownloadBeginResp{}, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return protocol.DownloadBeginResp{}, err
	}
	if info.IsDir() {
		_ = f.Close()
		return protocol.DownloadBeginResp{}, fmt.Errorf("%q is a directory", target)
	}
	id, err := protocol.GenerateNonce(12)
	if err != nil {
		_ = f.Close()
		return protocol.DownloadBeginResp{}, err
	}
	m.mu.Lock()
	m.downloads[id] = &downloadSession{
		id:        id,
		path:      target,
		file:      f,
		size:      info.Size(),
		createdAt: time.Now(),
	}
	m.mu.Unlock()
	return protocol.DownloadBeginResp{
		TransferID: id,
		Path:       target,
		Size:       info.Size(),
		ChunkSize:  protocol.FastChunkBytes,
		Parallel:   true,
	}, nil
}

// DownloadChunk reads a chunk at req.Offset (safe for concurrent ReadAt calls).
func (m *Manager) DownloadChunk(req protocol.DownloadChunkReq) (protocol.DownloadChunkResp, error) {
	m.mu.Lock()
	sess, ok := m.downloads[req.TransferID]
	m.mu.Unlock()
	if !ok {
		return protocol.DownloadChunkResp{}, fmt.Errorf("unknown download transfer id: %s", req.TransferID)
	}
	limit := req.Limit
	if limit <= 0 || limit > protocol.FastChunkBytes {
		limit = protocol.FastChunkBytes
	}
	buf := make([]byte, limit)
	n, err := sess.file.ReadAt(buf, req.Offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return protocol.DownloadChunkResp{}, err
	}
	eof := req.Offset+int64(n) >= sess.size
	resp := protocol.DownloadChunkResp{
		TransferID: req.TransferID,
		Offset:     req.Offset,
		DataBase64: base64.StdEncoding.EncodeToString(buf[:n]),
		EOF:        eof,
	}
	if eof {
		// Compute SHA-256 of the file once EOF is reached.
		if sha, err := fileSHA256(sess.path); err == nil {
			resp.SHA256 = sha
		}
	}
	return resp, nil
}

// DownloadEnd closes an active download session.
func (m *Manager) DownloadEnd(req protocol.DownloadEndReq) {
	m.mu.Lock()
	sess, ok := m.downloads[req.TransferID]
	if ok {
		delete(m.downloads, req.TransferID)
	}
	m.mu.Unlock()
	if ok {
		_ = sess.file.Close()
	}
}

// CleanupAll closes and removes all in-flight transfer sessions (e.g. on disconnect).
func (m *Manager) CleanupAll() {
	m.mu.Lock()
	ups := m.uploads
	downs := m.downloads
	m.uploads = make(map[string]*uploadSession)
	m.downloads = make(map[string]*downloadSession)
	m.mu.Unlock()
	for _, s := range ups {
		_ = s.tmpFile.Close()
		_ = os.Remove(s.tmpPath)
	}
	for _, s := range downs {
		_ = s.file.Close()
	}
}

func replaceFile(src, dst string) error {
	// On Windows os.Rename fails if dst exists; remove dst first as fallback.
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	_ = os.Remove(dst)
	return os.Rename(src, dst)
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
