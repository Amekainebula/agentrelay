package controller

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sync"
	"time"

	"agentrelay/internal/fsutil"
	"agentrelay/internal/protocol"
)

const ResumeLifetime = 30 * time.Minute
const transferIdle = 2 * time.Minute

var ErrIdle = errors.New("传输长时间无进展")

type boundSession struct{}
type resumeScope struct{}
type expectedPeer struct{}

// ForPeer pins a queued transfer to the original relay, TLS pin and device.
func ForPeer(ctx context.Context, peer string) context.Context {
	return context.WithValue(ctx, expectedPeer{}, peer)
}

type transferKey struct {
	scope, peer, local, remote string
	upload                     bool
}
type checkpoint struct {
	digest, id string
	offset     int64
	file       *os.File
	timer      *time.Timer
}

// WithResume enables bounded, in-process retries for a queue job or MCP session.
func WithResume(ctx context.Context, scope string) context.Context {
	return context.WithValue(ctx, resumeScope{}, scope)
}
func (c *Client) Peer() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return ""
	}
	return c.profile.Server + "\x00" + c.profile.TLSPin + "\x00" + c.profile.DeviceID
}
func (p *checkpoint) discard() {
	if p.file != nil {
		p.file.Close()
		os.Remove(p.file.Name())
	}
}
func (c *Client) ForgetTransfers(scope string) {
	c.checkpoints.Range(func(k, v any) bool {
		if (scope == "" || k.(transferKey).scope == scope) && c.checkpoints.CompareAndDelete(k, v) {
			p := v.(*checkpoint)
			p.timer.Stop()
			p.discard()
		}
		return true
	})
}
func (c *Client) transfer(ctx context.Context, local, remote string, upload bool) (context.Context, transferKey, *checkpoint, error) {
	scope, _ := ctx.Value(resumeScope{}).(string)
	abs, err := filepath.Abs(local)
	if err != nil {
		return ctx, transferKey{}, nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return ctx, transferKey{}, nil, errors.New("请先连接目标设备")
	}
	key := transferKey{scope, c.profile.Server + "\x00" + c.profile.TLSPin + "\x00" + c.profile.DeviceID, abs, remote, upload}
	if peer, ok := ctx.Value(expectedPeer{}).(string); ok && peer != key.peer {
		return ctx, key, nil, errors.New("目标已改变，已停止传输")
	}
	p := &checkpoint{}
	if v, ok := c.checkpoints.LoadAndDelete(key); ok {
		p = v.(*checkpoint)
		p.timer.Stop()
	}
	return context.WithValue(ctx, boundSession{}, c.conn), key, p, nil
}
func (c *Client) retain(ctx context.Context, key transferKey, p *checkpoint, err error) bool {
	if key.scope == "" || ctx.Err() != nil || err == nil {
		return false
	}
	c.mu.Lock()
	lost := c.conn != ctx.Value(boundSession{})
	c.mu.Unlock()
	if !lost && !errors.Is(err, ErrIdle) {
		return false
	}
	p.timer = time.AfterFunc(ResumeLifetime, func() {
		if c.checkpoints.CompareAndDelete(key, p) {
			p.discard()
		}
	})
	if old, ok := c.checkpoints.Swap(key, p); ok {
		prev := old.(*checkpoint)
		prev.timer.Stop()
		prev.discard()
	}
	return true
}
func (c *Client) transferCall(ctx context.Context, action string, in, out any) error {
	call, cancel := context.WithTimeoutCause(ctx, transferIdle, ErrIdle)
	defer cancel()
	err := c.Call(call, action, in, out)
	if err != nil && errors.Is(context.Cause(call), ErrIdle) {
		return ErrIdle
	}
	return err
}
func (c *Client) finishTransfer(ctx context.Context, action string, in any) {
	end, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	_ = c.Call(end, action, in, nil)
}

// chunks keeps the acknowledged prefix contiguous even when workers finish out of order.
func (c *Client) chunks(ctx context.Context, p *checkpoint, total int64, size int, parallel bool, progress func(int64, int64), run func(context.Context, int64, int) error) error {
	window, limit := 1, protocol.DefaultChunkBytes
	if parallel {
		window, limit = c.transferWindow(), protocol.FastChunkBytes
	}
	if size <= 0 || size > limit {
		size = limit
	}
	if total < 0 || p.offset < 0 || p.offset > total {
		return errors.New("传输大小或断点无效")
	}
	if progress != nil {
		progress(p.offset, total)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.offset == total {
		empty, cancel := context.WithTimeout(ctx, transferIdle)
		defer cancel()
		return run(empty, total, 0)
	}
	work, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	gate, _ := ctx.Value(gateKey{}).(*PauseGate)
	idle := time.NewTimer(transferIdle)
	defer idle.Stop()
	go func() {
		for {
			select {
			case <-work.Done():
				return
			case <-idle.C:
				if delay := gate.idleRemaining(); delay > 0 {
					idle.Reset(delay)
					continue
				}
				stop(ErrIdle)
				return
			}
		}
	}()
	var mu sync.Mutex
	next := p.offset
	done := make(map[int64]int64)
	var wg sync.WaitGroup
	for range window {
		wg.Go(func() {
			for work.Err() == nil {
				if gate.wait(work) != nil {
					return
				}
				mu.Lock()
				if next >= total {
					mu.Unlock()
					return
				}
				off := next
				n := min(total-off, int64(size))
				next += n
				mu.Unlock()
				if err := run(work, off, int(n)); err != nil {
					stop(err)
					return
				}
				mu.Lock()
				done[off] = n
				start := p.offset
				for done[p.offset] > 0 {
					n := done[p.offset]
					delete(done, p.offset)
					p.offset += n
				}
				if p.offset > start {
					idle.Reset(transferIdle)
				}
				if progress != nil && p.offset > start {
					progress(p.offset, total)
				}
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return context.Cause(work)
}

func (c *Client) UploadFileWithProgress(ctx context.Context, local, remote string, progress func(int64, int64)) (out protocol.UploadCommitResp, err error) {
	ctx, key, p, err := c.transfer(ctx, local, remote, true)
	if err != nil {
		return out, err
	}
	defer func() {
		if p.id != "" && err != nil && !c.retain(ctx, key, p, err) {
			c.finishTransfer(ctx, protocol.ActionUploadAbort, protocol.UploadAbortReq{TransferID: p.id})
		}
	}()
	f, err := os.Open(local)
	if err != nil {
		return out, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return out, err
	}
	if !info.Mode().IsRegular() {
		return out, errors.New("请选择普通文件")
	}
	total := info.Size()
	digest, err := localFileSHA256(local)
	if err != nil {
		return out, err
	}
	if p.digest != "" && p.digest != digest {
		return out, errors.New("上传源文件已变化，停止续传")
	}
	var b protocol.UploadBeginResp
	err = c.transferCall(ctx, protocol.ActionUploadBegin, protocol.UploadBeginReq{Path: remote, Size: total, SHA256: digest, MkdirParents: true, ResumeID: p.id, Resumable: key.scope != ""}, &b)
	if err != nil {
		return out, err
	}
	if b.TransferID == "" || (p.id != "" && (p.id != b.TransferID || !b.Resumable)) || (p.id == "" && b.Offset != 0) {
		return out, errors.New("无效的上传会话或断点")
	}
	p.id, p.digest, p.offset = b.TransferID, digest, b.Offset
	if !b.Resumable {
		key.scope = ""
	}
	useBin := c.Target().BinaryFrames && b.Binary
	err = c.chunks(ctx, p, total, b.ChunkSize, b.Parallel, progress, func(work context.Context, off int64, n int) error {
		if n == 0 {
			return nil
		}
		data := make([]byte, n)
		if _, err := f.ReadAt(data, off); err != nil {
			return err
		}
		var ack protocol.UploadChunkResp
		if useBin {
			if _, err := c.callBinary(work, protocol.ActionUploadChunk, protocol.UploadChunkReq{TransferID: b.TransferID, Offset: off}, data, &ack); err != nil {
				return err
			}
		} else {
			if err := c.Call(work, protocol.ActionUploadChunk, protocol.UploadChunkReq{TransferID: b.TransferID, Offset: off, DataBase64: base64.StdEncoding.EncodeToString(data)}, &ack); err != nil {
				return err
			}
		}
		if ack.TransferID != b.TransferID || ack.Received > total || ack.Received < int64(n) {
			return errors.New("上传分块确认无效")
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	if err = c.transferCall(ctx, protocol.ActionUploadCommit, protocol.UploadCommitReq{TransferID: b.TransferID, SHA256: digest}, &out); err != nil {
		return out, err
	}
	if out.Size != total || out.SHA256 != digest {
		return out, errors.New("上传未通过大小或 SHA-256 校验")
	}
	return out, nil
}

func verifyDownload(size, expected int64, local, remote, initial string) error {
	if size != expected {
		return io.ErrUnexpectedEOF
	}
	if remote == "" {
		return errors.New("缺少远端 SHA-256，下载未校验")
	}
	if local != remote || (initial != "" && initial != remote) {
		return errors.New("下载 SHA-256 校验失败，源文件可能已变化")
	}
	return nil
}

func (c *Client) DownloadFileWithProgress(ctx context.Context, remote, local string, progress func(int64, int64)) (out protocol.UploadCommitResp, err error) {
	ctx, key, p, err := c.transfer(ctx, local, remote, false)
	if err != nil {
		return out, err
	}
	defer func() {
		if p.file != nil && (p.digest == "" || !c.retain(ctx, key, p, err)) {
			p.discard()
		}
	}()
	var b protocol.DownloadBeginResp
	if err = c.transferCall(ctx, protocol.ActionDownloadBegin, protocol.DownloadBeginReq{Path: remote, WantDigest: key.scope != ""}, &b); err != nil {
		return out, err
	}
	if b.TransferID == "" || b.Size < 0 {
		return out, errors.New("下载会话无效")
	}
	defer func() {
		c.finishTransfer(ctx, protocol.ActionDownloadEnd, protocol.DownloadEndReq{TransferID: b.TransferID, Verified: err == nil})
	}()
	if p.digest != "" && p.digest != b.SHA256 {
		return out, errors.New("下载源文件已变化，停止续传")
	}
	p.digest = b.SHA256
	if p.file == nil {
		if err = os.MkdirAll(filepath.Dir(local), 0755); err != nil {
			return out, err
		}
		p.file, err = os.CreateTemp(filepath.Dir(local), ".agentrelay-dl-*")
		if err != nil {
			return out, err
		}
	}
	var (
		digestMu sync.Mutex
		digest   string
	)
	useBin := c.Target().BinaryFrames && b.Binary
	err = c.chunks(ctx, p, b.Size, b.ChunkSize, b.Parallel, progress, func(work context.Context, off int64, n int) error {
		var chunk protocol.DownloadChunkResp
		var data []byte
		if useBin {
			binData, cerr := c.callBinary(work, protocol.ActionDownloadChunk, protocol.DownloadChunkReq{TransferID: b.TransferID, Offset: off, Limit: max(n, 1), Binary: true}, nil, &chunk)
			if cerr != nil {
				return cerr
			}
			if len(binData) > 0 || chunk.DataBase64 == "" {
				data = binData
			} else {
				var derr error
				data, derr = base64.StdEncoding.DecodeString(chunk.DataBase64)
				if derr != nil {
					return errors.New("下载分块解码失败")
				}
			}
		} else {
			if cerr := c.Call(work, protocol.ActionDownloadChunk, protocol.DownloadChunkReq{TransferID: b.TransferID, Offset: off, Limit: max(n, 1)}, &chunk); cerr != nil {
				return cerr
			}
			var derr error
			data, derr = base64.StdEncoding.DecodeString(chunk.DataBase64)
			if derr != nil {
				return errors.New("下载分块解码失败")
			}
		}
		if chunk.Offset != off || chunk.TransferID != b.TransferID || len(data) != n || chunk.EOF != (off+int64(n) == b.Size) {
			return errors.New("下载分块不完整或位置错误")
		}
		if chunk.EOF {
			digestMu.Lock()
			digest = chunk.SHA256
			digestMu.Unlock()
		}
		if _, werr := p.file.WriteAt(data, off); werr != nil {
			return werr
		}
		return nil
	})
	if err != nil {
		return out, err
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	info, err := p.file.Stat()
	if err != nil {
		return out, err
	}
	path := p.file.Name()
	p.digest = "" // The staging file cannot be reused once closed.
	if err = p.file.Close(); err != nil {
		return out, err
	}
	got, err := localFileSHA256(path)
	if err != nil {
		return out, err
	}
	if err = verifyDownload(info.Size(), b.Size, got, digest, b.SHA256); err != nil {
		return out, err
	}
	if err = ctx.Err(); err != nil {
		return out, err
	}
	if err = fsutil.ReplaceFile(path, local); err != nil {
		return out, err
	}
	p.file = nil
	return protocol.UploadCommitResp{Path: local, Size: b.Size, SHA256: got}, nil
}
func (c *Client) HasCheckpoint(scope string) bool {
	found := false
	c.checkpoints.Range(func(k, v any) bool { found = k.(transferKey).scope == scope; return !found })
	return found
}
