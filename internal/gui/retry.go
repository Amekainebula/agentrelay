package gui

import (
	"agentrelay/internal/controller"
	"encoding/json"
	"net/http"
	"os"
	"time"
)

func (a *App) handleRetry(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID string `json:"id"`
	}
	if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&req) != nil || req.ID == "" {
		writeJSON(w, 400, map[string]string{"error": "任务无效"})
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	peer := a.ctrlClient.Peer()
	for _, e := range a.uploads {
		if e.task.ID == req.ID && e.task.Retryable && peer != "" && peer == e.peer && !a.ctrlInfo.ReadOnly {
			e.expiry.Stop()
			e.expiry = nil
			e.task.Retryable = false
			e.task.Status = "queued"
			e.task.Error = ""
			e.task.FinishedAt = ""
			if !a.uploadBusy {
				a.uploadBusy = true
				go a.runUploadQueue()
			}
			a.broadcastStateLocked()
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	for _, e := range a.downloads {
		if e.task.ID == req.ID && e.task.Retryable && peer != "" && peer == e.peer {
			e.expiry.Stop()
			e.expiry = nil
			e.task.Retryable = false
			e.task.Status = "queued"
			e.task.Error = ""
			e.task.FinishedAt = ""
			if !a.downloadBusy {
				a.downloadBusy = true
				go a.runDownloadQueue()
			}
			a.broadcastStateLocked()
			writeJSON(w, 200, map[string]bool{"ok": true})
			return
		}
	}
	writeJSON(w, 409, map[string]string{"error": "请重新连接原设备，或检查重试是否过期"})
}
func (a *App) dropUploadLocked(e *uploadEntry) {
	if e.expiry != nil {
		e.expiry.Stop()
		e.expiry = nil
	}
	e.task.Retryable = false
	a.ctrlClient.ForgetTransfers(e.task.ID)
	if e.tmpPath != "" {
		os.Remove(e.tmpPath)
		e.tmpPath = ""
	}
}
func (a *App) holdUploadLocked(e *uploadEntry) {
	e.task.Retryable = true
	var timer *time.Timer
	timer = time.AfterFunc(controller.ResumeLifetime, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if e.expiry == timer {
			a.dropUploadLocked(e)
			e.task.Error = "重试已过期，请重新传输"
			a.broadcastStateLocked()
		}
	})
	e.expiry = timer
}
func (a *App) dropDownloadLocked(e *downloadEntry) {
	if e.expiry != nil {
		e.expiry.Stop()
		e.expiry = nil
	}
	e.task.Retryable = false
	a.ctrlClient.ForgetTransfers(e.task.ID)
}
func (a *App) holdDownloadLocked(e *downloadEntry) {
	e.task.Retryable = true
	var timer *time.Timer
	timer = time.AfterFunc(controller.ResumeLifetime, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if e.expiry == timer {
			a.dropDownloadLocked(e)
			e.task.Error = "重试已过期，请重新传输"
			a.broadcastStateLocked()
		}
	})
	e.expiry = timer
}
