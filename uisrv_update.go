package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"engine/v2/faw5"
)

// apiUpdate edits an existing FAW 5 archive in place (atomically) through the
// shared updateFAW5Archive operation. Unchanged chunks are reused.
func (s *uiServer) apiUpdate(w http.ResponseWriter, r *http.Request) {
	if !uiMethodAllowed(w, r, http.MethodPost) {
		return
	}
	var req struct {
		Path     string `json:"path"`
		Password string `json:"password"`
		Changes  []struct {
			Kind    string `json:"kind"`
			Path    string `json:"path"`
			Source  string `json:"source"`
			NewName string `json:"new_name"`
		} `json:"changes"`
		Codec string `json:"codec"`
		Level int    `json:"level"`
	}
	if e := readUIBody(r, &req); e != nil {
		uiError(w, 400, e)
		return
	}
	if e := uiPasswordOK(req.Password); e != nil {
		uiError(w, 400, e)
		return
	}
	if strings.TrimSpace(req.Path) == "" {
		uiError(w, 400, errors.New(tr("Выберите файл или папку")))
		return
	}
	abs, e := filepath.Abs(req.Path)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	st, e := os.Stat(abs)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	if st.IsDir() {
		uiError(w, 400, errors.New(tr("Файл не является архивом")))
		return
	}
	if !st.Mode().IsRegular() {
		uiError(w, 400, errors.New(tr("Файл не является архивом")))
		return
	}
	version, e := archiveVersion(abs)
	if e != nil {
		uiError(w, 400, e)
		return
	}
	if version != 5 {
		uiError(w, 400, errors.New(tr("Редактировать можно только архивы FAW 5")))
		return
	}
	if len(req.Changes) == 0 {
		uiError(w, 400, errors.New(tr("Не указаны изменения архива")))
		return
	}
	if len(req.Changes) > 1000 {
		uiError(w, 400, errors.New("too many archive changes"))
		return
	}
	var ureq faw5UpdateRequest
	ureq.Changes = make([]faw5.Change, 0, len(req.Changes))
	for _, raw := range req.Changes {
		var c faw5.Change
		switch strings.ToLower(strings.TrimSpace(raw.Kind)) {
		case "add":
			c.Kind = faw5.ChangeAdd
		case "replace":
			c.Kind = faw5.ChangeReplace
		case "delete":
			c.Kind = faw5.ChangeDelete
		case "rename":
			c.Kind = faw5.ChangeRename
		default:
			uiError(w, 400, errors.New(tr("Неизвестная операция изменения архива")))
			return
		}
		c.Path = raw.Path
		c.Source = raw.Source
		if strings.TrimSpace(c.Source) != "" {
			srcAbs, se := filepath.Abs(c.Source)
			if se != nil {
				uiError(w, 400, se)
				return
			}
			c.Source = srcAbs
		}
		c.NewName = raw.NewName
		if se := faw5ChangeValidate(c); se != nil {
			uiError(w, 400, se)
			return
		}
		ureq.Changes = append(ureq.Changes, c)
	}
	switch strings.ToLower(strings.TrimSpace(req.Codec)) {
	case "":
		// keep the source archive codec
	case "auto":
		c := faw5.CodecAuto
		ureq.Codec = &c
	case "fe1":
		c := faw5.CodecFE1
		ureq.Codec = &c
	case "zstd":
		c := faw5.CodecZstd
		ureq.Codec = &c
	case "store":
		c := faw5.CodecStore
		ureq.Codec = &c
	default:
		uiError(w, 400, fmt.Errorf("unknown FAW 5 codec %q (use auto, fe1, zstd or store)", req.Codec))
		return
	}
	if req.Level < 0 || req.Level > 9 {
		uiError(w, 400, fmt.Errorf("invalid compression level %d (use 0..9)", req.Level))
		return
	}
	if req.Level > 0 {
		var lv faw5.Level
		switch req.Level {
		case 1:
			lv = faw5.LevelFast
		case 9:
			lv = faw5.LevelBest
		default:
			lv = faw5.LevelBalanced
		}
		ureq.Level = &lv
	}
	if !s.beginHeavy(w) {
		return
	}
	defer s.endHeavy()
	baseCtx, _ := uiWorkContext(r)
	ctx := withFAW4Options(baseCtx, faw4Options{Password: req.Password})
	ctx = withWebWorkProgress(ctx)
	defer endWebWorkProgressContext(ctx)
	stats, e := updateFAW5Archive(ctx, abs, ureq, nil)
	resp := map[string]any{"ok": e == nil, "path": abs}
	if e != nil {
		e = faw5Error(e)
		resp["error"] = e.Error()
		if code := archiveErrorCode(e); code != "" {
			resp["code"] = code
		}
	} else {
		resp["faw5"] = map[string]any{
			"reused":  stats.ReusedChunks,
			"new":     stats.NewChunks,
			"removed": stats.RemovedChunks,
			"stats": map[string]any{
				"files":         stats.Files,
				"dirs":          stats.Dirs,
				"raw_bytes":     stats.RawBytes,
				"unique_bytes":  stats.UniqueBytes,
				"unique_chunks": stats.UniqueChunks,
				"stored_bytes":  stats.StoredBytes,
				"dedup_saved":   stats.DedupSaved,
			},
		}
	}
	writeUIJSON(w, 200, resp)
}
