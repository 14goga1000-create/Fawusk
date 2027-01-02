package main

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"
)

var errUpdateNotReady = errors.New("update is not ready")

type uiUpdateJob struct {
	mu      sync.Mutex
	active  bool
	phase   string
	label   string
	percent int
	done    int64
	total   int64
	errMsg  string
	path    string
	sha     string
	info    updateInfo
}

var launchUpdateForServer = launchUpdateInstallerForServer

func (j *uiUpdateJob) snapshotLocked() map[string]any {
	return map[string]any{
		"active":      j.active,
		"phase":       j.phase,
		"label":       j.label,
		"percent":     j.percent,
		"done":        j.done,
		"total":       j.total,
		"error":       j.errMsg,
		"can_install": updateDownloadAvailable(j.info),
		"url":         j.info.URL,
	}
}

func (s *uiServer) updateSnapshot() map[string]any {
	j := &s.upd
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.snapshotLocked()
}

func (s *uiServer) failUpdateJob(msg string) {
	j := &s.upd
	j.mu.Lock()
	j.active = false
	j.phase = "error"
	j.errMsg = msg
	j.mu.Unlock()
}

func (s *uiServer) runUpdateJob() {
	j := &s.upd
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	info, ok, err := checkLatestUpdate(ctx)
	if err != nil {
		s.failUpdateJob(err.Error())
		return
	}
	if !ok {
		s.failUpdateJob(tr("У вас установлена последняя версия"))
		return
	}
	if !updateDownloadAvailable(info) {
		j.mu.Lock()
		j.info = info
		j.mu.Unlock()
		s.failUpdateJob(tr("В релизе нет установщика или SHA256SUMS.txt"))
		return
	}
	j.mu.Lock()
	j.label = info.Label
	j.info = info
	j.phase = "downloading"
	j.percent = 0
	j.done = 0
	j.total = info.AssetSize
	j.mu.Unlock()

	path, sha, err := downloadUpdateInstallerWithHash(ctx, info, func(done, total int64) {
		pct := 0
		if total > 0 {
			pct = int(done * 100 / total)
			if pct > 100 {
				pct = 100
			}
		}
		j.mu.Lock()
		j.done = done
		j.total = total
		j.percent = pct
		j.mu.Unlock()
	})
	if err != nil {
		s.failUpdateJob(err.Error())
		return
	}
	j.mu.Lock()
	j.path = path
	j.sha = sha
	j.percent = 100
	j.phase = "ready"
	j.errMsg = ""
	j.mu.Unlock()
}

func (s *uiServer) apiUpdateStart(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodPost) {
		return
	}
	j := &s.upd
	j.mu.Lock()
	if j.active && j.phase != "idle" && j.phase != "error" {
		snap := j.snapshotLocked()
		j.mu.Unlock()
		writeUIJSON(w, 200, map[string]any{"ok": true, "job": snap})
		return
	}
	j.active = true
	j.phase = "checking"
	j.label = ""
	j.percent = 0
	j.done = 0
	j.total = 0
	j.errMsg = ""
	j.path = ""
	j.sha = ""
	j.info = updateInfo{}
	snap := j.snapshotLocked()
	j.mu.Unlock()
	go s.runUpdateJob()
	writeUIJSON(w, 200, map[string]any{"ok": true, "job": snap})
}

func (s *uiServer) apiUpdateStatus(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodGet, http.MethodPost) {
		return
	}
	writeUIJSON(w, 200, map[string]any{"ok": true, "job": s.updateSnapshot()})
}

func (s *uiServer) apiUpdateInstall(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodPost) {
		return
	}
	j := &s.upd
	j.mu.Lock()
	if j.phase != "ready" || j.path == "" {
		j.mu.Unlock()
		uiError(w, http.StatusConflict, errUpdateNotReady)
		return
	}
	path := j.path
	sha := j.sha
	j.phase = "installing"
	j.mu.Unlock()
	if err := verifyUpdateInstallerHash(path, sha); err != nil {
		j.mu.Lock()
		j.phase = "error"
		j.errMsg = tr("Установщик не найден")
		j.active = false
		j.mu.Unlock()
		uiError(w, http.StatusBadRequest, errUpdateNotReady)
		return
	}
	if err := launchUpdateForServer(path); err != nil {
		j.mu.Lock()
		j.phase = "ready"
		j.errMsg = err.Error()
		j.mu.Unlock()
		uiError(w, http.StatusInternalServerError, err)
		return
	}
	writeUIJSON(w, 200, map[string]any{"ok": true, "closing": true})
	go func() {
		time.Sleep(350 * time.Millisecond)
		if s.onQuit != nil {
			s.onQuit()
		} else {
			s.shutdown()
		}
	}()
}
