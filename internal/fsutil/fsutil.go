package fsutil

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"agentrelay/internal/protocol"
)

// Manager handles sandboxed filesystem operations and chunked transfers.
type Manager struct {
	rootDir       string
	readOnly      bool
	protectedDirs []string

	commitMu  sync.Mutex // serialize edits, replacement and deletion by this agent
	mu        sync.Mutex
	uploads   map[string]*uploadSession
	downloads map[string]*downloadSession
}

type uploadSession struct {
	lastActivity time.Time
	resumable    bool
	expiry       *time.Timer
	mu           sync.Mutex
	id           string
	targetPath   string
	tmpFile      *os.File
	tmpPath      string
	expectedSz   int64
	received     int64
	chunks       map[int64]int64
	shaHint      string
	createdAt    time.Time
}

type downloadSession struct {
	digest    string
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
		rootDir:       cleanRoot,
		readOnly:      readOnly,
		protectedDirs: defaultProtectedDirs(),
		uploads:       make(map[string]*uploadSession),
		downloads:     make(map[string]*downloadSession),
	}, nil
}

func defaultProtectedDirs() []string {
	var dirs []string
	if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
		for _, sub := range []string{"AgentRelay", "agentrelay"} {
			p := filepath.Clean(filepath.Join(cfgDir, sub))
			if res, rerr := resolveWithExistingAncestor(p); rerr == nil {
				p = res
			}
			dirs = append(dirs, p)
		}
	}
	return dirs
}

// AddProtectedPaths registers additional directories or files that remote
// filesystem operations are forbidden to read, modify, or delete.
func (m *Manager) AddProtectedPaths(paths ...string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, raw := range paths {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		abs, err := filepath.Abs(raw)
		if err != nil {
			continue
		}
		if res, rerr := resolveWithExistingAncestor(abs); rerr == nil {
			abs = res
		}
		m.protectedDirs = append(m.protectedDirs, filepath.Clean(abs))
	}
}

func stripWindowsDevicePrefix(p string) string {
	if runtime.GOOS != "windows" {
		return p
	}
	if strings.HasPrefix(p, `\\?\UNC\`) || strings.HasPrefix(p, `\\?\unc\`) {
		return `\\` + p[len(`\\?\UNC\`):]
	}
	if strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `\\.\`) {
		return p[4:]
	}
	return p
}

func sameOrChildPath(parent, target string) bool {
	parent = filepath.Clean(stripWindowsDevicePrefix(parent))
	target = filepath.Clean(stripWindowsDevicePrefix(target))
	if runtime.GOOS == "windows" {
		parent = strings.ToLower(parent)
		target = strings.ToLower(target)
	}
	rel, err := filepath.Rel(parent, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func (m *Manager) isProtected(resolved string) bool {
	m.mu.Lock()
	dirs := append([]string(nil), m.protectedDirs...)
	m.mu.Unlock()
	for _, pd := range dirs {
		if pd != "" && sameOrChildPath(pd, resolved) {
			return true
		}
	}
	return false
}

func (m *Manager) containsProtected(resolved string) bool {
	m.mu.Lock()
	dirs := append([]string(nil), m.protectedDirs...)
	m.mu.Unlock()
	for _, pd := range dirs {
		if pd != "" && sameOrChildPath(resolved, pd) {
			return true
		}
	}
	return false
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

	var candidate string
	if p == "" || p == "." {
		candidate = filepath.Clean(m.DefaultCwd())
	} else if filepath.IsAbs(p) {
		candidate = filepath.Clean(p)
	} else {
		candidate = filepath.Clean(filepath.Join(m.DefaultCwd(), p))
	}

	// Evaluate symlinks for the deepest existing ancestor so non-existent targets stay checked.
	resolved, err := resolveWithExistingAncestor(candidate)
	if err != nil {
		return "", err
	}
	if m.isProtected(resolved) || m.isProtected(candidate) {
		return "", errors.New("安全拦截：禁止远程访问 AgentRelay 安全配置目录")
	}

	if m.rootDir == "" {
		return candidate, nil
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
			Revision:  textRevision(nil, offset, info.Size()),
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
		Revision:  textRevision(data, offset, info.Size()),
		TotalSize: info.Size(),
		EOF:       eof,
	}, nil
}

func textRevision(data []byte, offset, size int64) string {
	if offset != 0 || int64(len(data)) != size || !utf8.Valid(data) {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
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
	if req.ExpectedRevision != "" && (req.Append || req.MkdirParents) {
		return protocol.WriteFileResp{}, errors.New("invalid conditional edit")
	}
	m.commitMu.Lock()
	defer m.commitMu.Unlock()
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
	if req.ExpectedRevision != "" {
		// Check immediately before replacement, after writing the temporary file.
		hash, err := fileSHA256(target)
		if err != nil || hash != req.ExpectedRevision {
			return protocol.WriteFileResp{}, errors.New("文件已更改或无法读取，请重新打开后再编辑")
		}
	}
	if err := ReplaceFile(tmpPath, target); err != nil {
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
	m.commitMu.Lock()
	defer m.commitMu.Unlock()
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
	resolved, rerr := resolveWithExistingAncestor(clean)
	if rerr != nil {
		return protocol.DeleteResp{}, rerr
	}
	if m.containsProtected(resolved) || m.containsProtected(clean) {
		return protocol.DeleteResp{}, errors.New("安全拦截：禁止删除包含 AgentRelay 安全配置目录的路径")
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

func sameCanonicalPath(a, b string) bool {
	a = filepath.Clean(stripWindowsDevicePrefix(a))
	b = filepath.Clean(stripWindowsDevicePrefix(b))
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func isStrictChildPath(parent, target string) bool {
	return sameOrChildPath(parent, target) && !sameCanonicalPath(parent, target)
}

func pickUniquePath(dst string, isCopy bool, isDir bool) string {
	dir := filepath.Dir(dst)
	base := filepath.Base(dst)
	ext := ""
	stem := base
	if !isDir {
		ext = filepath.Ext(base)
		stem = strings.TrimSuffix(base, ext)
		if stem == "" {
			stem = base
			ext = ""
		}
	}
	for i := 1; i <= 9999; i++ {
		var name string
		if isCopy {
			if i == 1 {
				name = stem + " - 副本" + ext
			} else {
				name = fmt.Sprintf("%s - 副本 (%d)%s", stem, i, ext)
			}
		} else {
			name = fmt.Sprintf("%s (%d)%s", stem, i+1, ext)
		}
		cand := filepath.Join(dir, name)
		if _, err := os.Lstat(cand); os.IsNotExist(err) {
			return cand
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().UnixNano(), ext))
}

// A staged move records exactly which objects were copied. Never recursively
// delete a live source tree after enumerating it.
type movedEntry struct {
	path   string
	info   os.FileInfo
	digest [sha256.Size]byte
}

type stagedCopy struct {
	ctx      context.Context
	buf      []byte
	entries  int
	bytes    int64
	moving   bool
	manifest []movedEntry
}

type cancelReader struct {
	ctx context.Context
	r   io.Reader
}

func (r cancelReader) Read(b []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.r.Read(b)
}

// Mask ReaderFrom and WriterTo so even large files observe cancellation between chunks.
func (op *stagedCopy) stream(dst io.Writer, src io.Reader) (int64, error) {
	if op.buf == nil {
		op.buf = make([]byte, 1<<20)
	}
	return io.CopyBuffer(struct{ io.Writer }{dst}, cancelReader{op.ctx, src}, op.buf)
}

func (op *stagedCopy) copyRegularFile(src, dst string, entry *movedEntry) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	perm := entry.info.Mode().Perm()
	if perm == 0 {
		perm = 0o644
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	var w io.Writer = out
	h := sha256.New()
	if op.moving {
		w = io.MultiWriter(out, h)
	}
	n, err := op.stream(w, in)
	if err == nil && op.moving {
		err = out.Sync()
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if n != entry.info.Size() {
		return fmt.Errorf("复制期间文件大小已变化: %s", src)
	}
	if op.moving {
		copy(entry.digest[:], h.Sum(nil))
	}
	op.bytes += n
	return nil
}

func unchanged(entry movedEntry) bool {
	cur, err := os.Lstat(entry.path)
	return err == nil && os.SameFile(entry.info, cur) && entry.info.Mode() == cur.Mode() &&
		(cur.IsDir() || (cur.Size() == entry.info.Size() && cur.ModTime().Equal(entry.info.ModTime())))
}

func (op *stagedCopy) cleanSource() error {
	// Entries are in postorder. Remove refuses nonempty directories, including
	// files created after the copy. Preserve edited or replaced files as well.
	for _, entry := range op.manifest {
		if err := op.ctx.Err(); err != nil {
			return err
		}
		if !unchanged(entry) {
			return fmt.Errorf("源项目已变化: %s", entry.path)
		}
		if entry.info.Mode().IsRegular() {
			in, err := os.Open(entry.path)
			if err != nil {
				return err
			}
			h := sha256.New()
			_, err = op.stream(h, in)
			in.Close()
			if err != nil {
				return err
			}
			if [sha256.Size]byte(h.Sum(nil)) != entry.digest || !unchanged(entry) {
				return fmt.Errorf("源文件已变化: %s", entry.path)
			}
		}
		if err := op.ctx.Err(); err != nil {
			return err
		}
		if err := os.Remove(entry.path); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) copyEntryRecursive(src, dst, finalDst string, op *stagedCopy) error {
	if err := op.ctx.Err(); err != nil {
		return err
	}
	if m.isProtected(src) {
		return errors.New("安全拦截：禁止复制受保护的 AgentRelay 配置目录")
	}
	info, err := os.Lstat(src)
	if err != nil {
		return err
	}
	entry := movedEntry{path: src, info: info}
	mode := info.Mode()
	if mode&os.ModeSymlink != 0 {
		linkTarget, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if m.rootDir != "" {
			check := linkTarget
			if !filepath.IsAbs(check) {
				check = filepath.Join(filepath.Dir(finalDst), check)
			}
			if _, err := m.Resolve(check); err != nil {
				return fmt.Errorf("拒绝复制指向沙盒外的符号链接: %s", filepath.Base(src))
			}
		}
		if err := os.Symlink(linkTarget, dst); err != nil {
			return err
		}
	} else if info.IsDir() {
		perm := mode.Perm()
		if perm == 0 {
			perm = 0o755
		}
		if err := os.MkdirAll(dst, perm|0o700); err != nil {
			return err
		}
		items, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, item := range items {
			if err := m.copyEntryRecursive(
				filepath.Join(src, item.Name()),
				filepath.Join(dst, item.Name()),
				filepath.Join(finalDst, item.Name()),
				op,
			); err != nil {
				return err
			}
		}
	} else if !mode.IsRegular() {
		return fmt.Errorf("不支持复制特殊文件类型: %s", filepath.Base(src))
	} else if err := op.copyRegularFile(src, dst, &entry); err != nil {
		return err
	}
	op.entries++
	if op.moving {
		op.manifest = append(op.manifest, entry)
	}
	return nil
}

func uniqueStagePath(parentDir, prefix string) string {
	nonce, err := protocol.GenerateNonce(6)
	if err != nil || nonce == "" {
		nonce = fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return filepath.Join(parentDir, fmt.Sprintf(".agentrelay-%s-%s", prefix, nonce))
}

// commitPath handles both staged copies and same-volume moves. All checks
// after conflict resolution apply to the final destination under the commit lock.
func (m *Manager) commitPath(ctx context.Context, src, stage, dst string, overwrite, autoRename, isCopy, isDir bool) (string, error) {
	m.commitMu.Lock()
	defer m.commitMu.Unlock()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	_, err := os.Lstat(dst)
	exists := err == nil
	if exists {
		if autoRename {
			dst = pickUniquePath(dst, isCopy, isDir)
			exists = false
		} else if !overwrite {
			return "", protocol.TargetExists(filepath.Base(dst))
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	if _, err := m.Resolve(dst); err != nil {
		return "", err
	}
	if filepath.Dir(dst) == dst || (m.rootDir != "" && sameCanonicalPath(dst, m.rootDir)) {
		return "", errors.New("禁止覆盖根目录")
	}
	if err := checkDestination(src, dst, isDir); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	var backup string
	if exists {
		backup = uniqueStagePath(filepath.Dir(dst), "bak")
		if err := os.Rename(dst, backup); err != nil {
			return "", err
		}
	}
	if err := os.Rename(stage, dst); err != nil {
		if backup != "" {
			if restore := os.Rename(backup, dst); restore != nil {
				return "", fmt.Errorf("还原失败，原项目保留在 %s: %w", backup, restore)
			}
		}
		return "", err
	}
	if backup != "" {
		_ = os.RemoveAll(backup)
	}
	return dst, nil
}

func checkDestination(src, dst string, isDir bool) error {
	sr, err := resolveWithExistingAncestor(src)
	if err != nil {
		return err
	}
	dr, err := resolveWithExistingAncestor(dst)
	if err != nil {
		return err
	}
	if sameCanonicalPath(sr, dr) || sameOrChildPath(dst, src) || isStrictChildPath(dr, sr) {
		return errors.New("不能覆盖源项目或其父目录")
	}
	if isDir && (isStrictChildPath(src, dst) || isStrictChildPath(sr, dr)) {
		return errors.New("不能将文件夹放到其子目录中")
	}
	return nil
}

// Copy copies a file or directory on the target filesystem.
func (m *Manager) Copy(req protocol.CopyReq) (protocol.CopyResp, error) {
	return m.CopyContext(context.Background(), req)
}

func (m *Manager) CopyContext(ctx context.Context, req protocol.CopyReq) (protocol.CopyResp, error) {
	if err := ctx.Err(); err != nil {
		return protocol.CopyResp{}, err
	}
	if m.readOnly {
		return protocol.CopyResp{}, errors.New("agent is running in read-only mode")
	}
	if strings.TrimSpace(req.Src) == "" || strings.TrimSpace(req.Dst) == "" {
		return protocol.CopyResp{}, errors.New("src and dst are required")
	}
	src, err := m.Resolve(req.Src)
	if err != nil {
		return protocol.CopyResp{}, err
	}
	dst, err := m.Resolve(req.Dst)
	if err != nil {
		return protocol.CopyResp{}, err
	}
	srcClean := filepath.Clean(src)
	dstClean := filepath.Clean(dst)

	srcRes, err := resolveWithExistingAncestor(srcClean)
	if err != nil {
		return protocol.CopyResp{}, err
	}
	dstRes, err := resolveWithExistingAncestor(dstClean)
	if err != nil {
		return protocol.CopyResp{}, err
	}
	if m.containsProtected(srcRes) || m.containsProtected(srcClean) || m.containsProtected(dstRes) || m.containsProtected(dstClean) {
		return protocol.CopyResp{}, errors.New("安全拦截：禁止复制或覆盖包含 AgentRelay 安全配置目录的路径")
	}

	srcInfo, err := os.Lstat(srcClean)
	if err != nil {
		return protocol.CopyResp{}, err
	}
	if srcInfo.IsDir() && (isStrictChildPath(srcClean, dstClean) || isStrictChildPath(srcRes, dstRes)) {
		return protocol.CopyResp{}, errors.New("不能将文件夹复制到自身或其子目录中")
	}

	same := sameCanonicalPath(srcClean, dstClean)
	if same {
		if !req.AutoRename {
			return protocol.CopyResp{}, protocol.TargetExists(filepath.Base(dstClean))
		}
		dstClean = pickUniquePath(dstClean, true, srcInfo.IsDir())
	} else if _, serr := os.Lstat(dstClean); serr == nil {
		if req.AutoRename {
			dstClean = pickUniquePath(dstClean, true, srcInfo.IsDir())
		} else if !req.Overwrite {
			return protocol.CopyResp{}, protocol.TargetExists(filepath.Base(dstClean))
		} else if filepath.Dir(dstClean) == dstClean || (m.rootDir != "" && sameCanonicalPath(dstClean, m.rootDir)) {
			return protocol.CopyResp{}, errors.New("禁止覆盖根目录")
		}
	} else if !os.IsNotExist(serr) {
		return protocol.CopyResp{}, serr
	}

	if _, err := m.Resolve(dstClean); err != nil {
		return protocol.CopyResp{}, err
	}
	if err := checkDestination(srcClean, dstClean, srcInfo.IsDir()); err != nil {
		return protocol.CopyResp{}, err
	}
	parentDir := filepath.Dir(dstClean)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return protocol.CopyResp{}, err
	}

	// Copy into a unique sibling staging path without holding commitMu so concurrent I/O is not blocked.
	stagePath := uniqueStagePath(parentDir, "copy")
	op := &stagedCopy{ctx: ctx}
	if err := m.copyEntryRecursive(srcClean, stagePath, dstClean, op); err != nil {
		_ = os.RemoveAll(stagePath)
		return protocol.CopyResp{}, err
	}

	committedDst, err := m.commitPath(ctx, srcClean, stagePath, dstClean, req.Overwrite, req.AutoRename, true, srcInfo.IsDir())
	if err != nil {
		_ = os.RemoveAll(stagePath)
		return protocol.CopyResp{}, err
	}

	return protocol.CopyResp{
		Src:     srcClean,
		Dst:     committedDst,
		IsDir:   srcInfo.IsDir(),
		Entries: op.entries,
		Bytes:   op.bytes,
	}, nil
}

// Move moves or renames a file or directory on the target filesystem.
// Falls back to copy+remove if os.Rename fails across filesystems/volumes.
func (m *Manager) Move(req protocol.MoveReq) (protocol.MoveResp, error) {
	return m.MoveContext(context.Background(), req)
}

func (m *Manager) MoveContext(ctx context.Context, req protocol.MoveReq) (protocol.MoveResp, error) {
	if err := ctx.Err(); err != nil {
		return protocol.MoveResp{}, err
	}
	if m.readOnly {
		return protocol.MoveResp{}, errors.New("agent is running in read-only mode")
	}
	if strings.TrimSpace(req.Src) == "" || strings.TrimSpace(req.Dst) == "" {
		return protocol.MoveResp{}, errors.New("src and dst are required")
	}
	src, err := m.Resolve(req.Src)
	if err != nil {
		return protocol.MoveResp{}, err
	}
	dst, err := m.Resolve(req.Dst)
	if err != nil {
		return protocol.MoveResp{}, err
	}
	srcClean := filepath.Clean(src)
	dstClean := filepath.Clean(dst)

	if filepath.Dir(srcClean) == srcClean {
		return protocol.MoveResp{}, errors.New("禁止移动文件系统根目录")
	}
	if m.rootDir != "" && sameCanonicalPath(srcClean, m.rootDir) {
		return protocol.MoveResp{}, errors.New("禁止移动沙盒根目录")
	}

	srcRes, err := resolveWithExistingAncestor(srcClean)
	if err != nil {
		return protocol.MoveResp{}, err
	}
	dstRes, err := resolveWithExistingAncestor(dstClean)
	if err != nil {
		return protocol.MoveResp{}, err
	}
	if m.containsProtected(srcRes) || m.containsProtected(srcClean) || m.containsProtected(dstRes) || m.containsProtected(dstClean) {
		return protocol.MoveResp{}, errors.New("安全拦截：禁止移动或覆盖包含 AgentRelay 安全配置目录的路径")
	}

	srcInfo, err := os.Lstat(srcClean)
	if err != nil {
		return protocol.MoveResp{}, err
	}
	if srcInfo.IsDir() && (isStrictChildPath(srcClean, dstClean) || isStrictChildPath(srcRes, dstRes)) {
		return protocol.MoveResp{}, errors.New("不能将文件夹移动到自身或其子目录中")
	}

	// Same path: no-op if exact match; allow case-only rename on Windows (never match symlinks to target).
	if sameCanonicalPath(srcClean, dstClean) {
		if srcClean == dstClean {
			return protocol.MoveResp{Src: srcClean, Dst: dstClean, IsDir: srcInfo.IsDir()}, nil
		}
		m.commitMu.Lock()
		err := ctx.Err()
		if err == nil {
			err = os.Rename(srcClean, dstClean)
		}
		m.commitMu.Unlock()
		if err != nil {
			return protocol.MoveResp{}, err
		}
		return protocol.MoveResp{Src: srcClean, Dst: dstClean, IsDir: srcInfo.IsDir()}, nil
	}

	parentDir := filepath.Dir(dstClean)
	if err := os.MkdirAll(parentDir, 0o755); err != nil {
		return protocol.MoveResp{}, err
	}

	movedTo, err := m.commitPath(ctx, srcClean, srcClean, dstClean, req.Overwrite, req.AutoRename, false, srcInfo.IsDir())
	if err == nil {
		return protocol.MoveResp{Src: srcClean, Dst: movedTo, IsDir: srcInfo.IsDir()}, nil
	}
	// Windows returns ERROR_NOT_SAME_DEVICE (17) rather than POSIX EXDEV.
	if !errors.Is(err, syscall.EXDEV) && !(runtime.GOOS == "windows" && errors.Is(err, syscall.Errno(17))) {
		return protocol.MoveResp{}, err
	}
	stagePath := uniqueStagePath(parentDir, "move")
	op := &stagedCopy{ctx: ctx, moving: true}
	if err := m.copyEntryRecursive(srcClean, stagePath, dstClean, op); err != nil {
		_ = os.RemoveAll(stagePath)
		return protocol.MoveResp{}, err
	}
	committedDst, err := m.commitPath(ctx, srcClean, stagePath, dstClean, req.Overwrite, req.AutoRename, false, srcInfo.IsDir())
	if err != nil {
		_ = os.RemoveAll(stagePath)
		return protocol.MoveResp{}, err
	}
	if err := op.cleanSource(); err != nil {
		return protocol.MoveResp{}, fmt.Errorf("目标已保存到 %s，源项目未全部清理，请核对两处内容: %w", committedDst, err)
	}
	return protocol.MoveResp{Src: srcClean, Dst: committedDst, IsDir: srcInfo.IsDir()}, nil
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
	if req.ResumeID != "" {
		m.mu.Lock()
		defer m.mu.Unlock()
		sess := m.uploads[req.ResumeID]
		if sess == nil || !sess.resumable {
			return protocol.UploadBeginResp{}, errors.New("上传断点已过期，请重新上传")
		}
		if sess.targetPath != target || sess.expectedSz != req.Size || req.SHA256 == "" || req.SHA256 != sess.shaHint {
			return protocol.UploadBeginResp{}, errors.New("上传源文件或目标已变化，停止续传")
		}
		sess.mu.Lock()
		defer sess.mu.Unlock()
		sess.lastActivity = time.Now()
		var prefix int64
		for sess.chunks[prefix] > 0 {
			prefix += sess.chunks[prefix]
		}
		return protocol.UploadBeginResp{TransferID: sess.id, Path: target, ChunkSize: protocol.FastChunkBytes, Parallel: true, Resumable: true, Offset: prefix}, nil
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
		resumable:  req.Resumable && req.SHA256 != "",
		id:         id,
		targetPath: target,
		tmpFile:    tmp,
		tmpPath:    tmp.Name(),
		expectedSz: req.Size,
		chunks:     make(map[int64]int64),
		shaHint:    strings.ToLower(strings.TrimSpace(req.SHA256)),
		createdAt:  time.Now(),
	}
	m.watchUploadLocked(m.uploads[id])
	m.mu.Unlock()

	return protocol.UploadBeginResp{
		Resumable:  req.Resumable && req.SHA256 != "",
		TransferID: id,
		Path:       target,
		ChunkSize:  protocol.FastChunkBytes,
		Parallel:   true,
	}, nil
}

// UploadChunk writes one base64-encoded chunk to an active upload.
func (m *Manager) UploadChunk(req protocol.UploadChunkReq) (protocol.UploadChunkResp, error) {
	data, err := base64.StdEncoding.DecodeString(req.DataBase64)
	if err != nil {
		return protocol.UploadChunkResp{}, fmt.Errorf("decode base64 chunk: %w", err)
	}
	return m.UploadChunkRaw(req.TransferID, req.Offset, data)
}

// UploadChunkRaw writes one raw binary chunk (sequential or out-of-order parallel) to an active upload.
func (m *Manager) UploadChunkRaw(transferID string, offset int64, data []byte) (protocol.UploadChunkResp, error) {
	m.mu.Lock()
	sess, ok := m.uploads[transferID]
	if ok {
		sess.lastActivity = time.Now()
	}
	m.mu.Unlock()
	if !ok {
		return protocol.UploadChunkResp{}, fmt.Errorf("unknown upload transfer id: %s", transferID)
	}
	if offset < 0 {
		return protocol.UploadChunkResp{}, fmt.Errorf("invalid negative chunk offset: %d", offset)
	}
	if len(data) == 0 || len(data) > protocol.FastChunkBytes || (sess.expectedSz >= 0 && offset > sess.expectedSz-int64(len(data))) {
		return protocol.UploadChunkResp{}, errors.New("invalid chunk length")
	}
	sess.mu.Lock()
	defer sess.mu.Unlock()
	if prev, seen := sess.chunks[offset]; seen && prev != int64(len(data)) {
		return protocol.UploadChunkResp{}, errors.New("conflicting duplicate chunk")
	}
	if _, err := sess.tmpFile.WriteAt(data, offset); err != nil {
		return protocol.UploadChunkResp{}, err
	}
	if _, seen := sess.chunks[offset]; !seen {
		sess.chunks[offset] = int64(len(data))
		sess.received += int64(len(data))
	}
	received := sess.received
	return protocol.UploadChunkResp{
		TransferID: transferID,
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
	defer sess.mu.Unlock()
	if sess.expiry != nil {
		sess.expiry.Stop()
	}
	received := sess.received
	stat, statErr := sess.tmpFile.Stat()
	if err := sess.tmpFile.Close(); err != nil {
		_ = os.Remove(sess.tmpPath)
		return protocol.UploadCommitResp{}, err
	}
	if statErr != nil || stat.Size() != received || (sess.expectedSz >= 0 && received != sess.expectedSz) {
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
	if expectedSHA == "" || expectedSHA != gotSHA || (sess.shaHint != "" && sess.shaHint != gotSHA) {
		_ = os.Remove(sess.tmpPath)
		return protocol.UploadCommitResp{}, fmt.Errorf("sha256 mismatch: got %s, expected %s", gotSHA, expectedSHA)
	}
	m.commitMu.Lock()
	defer m.commitMu.Unlock()
	if err := ReplaceFile(sess.tmpPath, sess.targetPath); err != nil {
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
		if sess.expiry != nil {
			sess.expiry.Stop()
		}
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
	var digest string
	if req.WantDigest {
		digest, err = fileSHA256(target)
		if err != nil {
			_ = f.Close()
			return protocol.DownloadBeginResp{}, err
		}
	}
	m.mu.Lock()
	m.downloads[id] = &downloadSession{
		digest:    digest,
		id:        id,
		path:      target,
		file:      f,
		size:      info.Size(),
		createdAt: time.Now(),
	}
	m.mu.Unlock()
	return protocol.DownloadBeginResp{
		SHA256:     digest,
		TransferID: id,
		Path:       target,
		Size:       info.Size(),
		ChunkSize:  protocol.FastChunkBytes,
		Parallel:   true,
	}, nil
}

// DownloadChunk reads a base64-encoded chunk at req.Offset.
func (m *Manager) DownloadChunk(req protocol.DownloadChunkReq) (protocol.DownloadChunkResp, error) {
	resp, raw, err := m.DownloadChunkRaw(req)
	if err != nil {
		return protocol.DownloadChunkResp{}, err
	}
	resp.DataBase64 = base64.StdEncoding.EncodeToString(raw)
	return resp, nil
}

// DownloadChunkRaw reads raw chunk bytes at req.Offset (safe for concurrent ReadAt calls).
func (m *Manager) DownloadChunkRaw(req protocol.DownloadChunkReq) (protocol.DownloadChunkResp, []byte, error) {
	m.mu.Lock()
	sess, ok := m.downloads[req.TransferID]
	m.mu.Unlock()
	if !ok {
		return protocol.DownloadChunkResp{}, nil, fmt.Errorf("unknown download transfer id: %s", req.TransferID)
	}
	limit := req.Limit
	if limit <= 0 || limit > protocol.FastChunkBytes {
		limit = protocol.FastChunkBytes
	}
	buf := make([]byte, limit)
	n, err := sess.file.ReadAt(buf, req.Offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return protocol.DownloadChunkResp{}, nil, err
	}
	eof := req.Offset+int64(n) >= sess.size
	resp := protocol.DownloadChunkResp{
		TransferID: req.TransferID,
		Offset:     req.Offset,
		EOF:        eof,
	}
	if eof {
		sha, err := fileSHA256(sess.path)
		if err != nil {
			return protocol.DownloadChunkResp{}, nil, fmt.Errorf("无法校验下载文件: %w", err)
		}
		if sess.digest != "" && sha != sess.digest {
			return protocol.DownloadChunkResp{}, nil, errors.New("下载源文件已修改")
		}
		resp.SHA256 = sha
	}
	return resp, buf[:n], nil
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

// Suspend closes readers but keeps explicitly resumable uploads for a bounded reconnect window.
func (m *Manager) Suspend() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.downloads {
		_ = s.file.Close()
		delete(m.downloads, id)
	}
	for id, s := range m.uploads {
		if !s.resumable {
			delete(m.uploads, id)
			_ = s.tmpFile.Close()
			_ = os.Remove(s.tmpPath)
		}
	}
}

// watchUploadLocked expires stalled sessions even when the connection stays open.
func (m *Manager) watchUploadLocked(s *uploadSession) {
	const lifetime = 30 * time.Minute
	s.lastActivity = time.Now()
	s.expiry = time.AfterFunc(lifetime, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.uploads[s.id] != s {
			return
		}
		if left := lifetime - time.Since(s.lastActivity); left > 0 {
			s.expiry.Reset(left)
			return
		}
		delete(m.uploads, s.id)
		_ = s.tmpFile.Close()
		_ = os.Remove(s.tmpPath)
	})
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
		if s.expiry != nil {
			s.expiry.Stop()
		}
		_ = s.tmpFile.Close()
		_ = os.Remove(s.tmpPath)
	}
	for _, s := range downs {
		_ = s.file.Close()
	}
}

// ReplaceFile commits an already verified temporary file in the same directory.
func ReplaceFile(src, dst string) error {
	// Preserve the original on failure. Never delete the destination to retry.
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
