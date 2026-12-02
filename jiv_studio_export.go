package main

import (
	"archive/zip"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

func studioWriteZip(w io.Writer, ws *Workspace) error {
	entries, err := dirEntries(ws.Root)
	if err != nil {
		return err
	}
	z := zip.NewWriter(w)
	for _, e := range entries {
		dst, err := z.Create(e.Path)
		if err != nil {
			_ = z.Close()
			return err
		}
		src, err := e.Open()
		if err != nil {
			_ = z.Close()
			return err
		}
		n, err := io.Copy(dst, io.LimitReader(src, e.Size+1))
		cerr := src.Close()
		if err != nil || cerr != nil || n != e.Size {
			_ = z.Close()
			return errors.New("workspace file could not be exported intact")
		}
	}
	return z.Close()
}

// An explicit user review is required by the UI. No original files are changed.
func apiStudioExport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		File        string `json:"file"`
		SHA256      string `json:"sha256"`
		Replacement string `json:"replacement"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if len(req.Replacement) > 24000 || strings.TrimSpace(req.Replacement) == "" || !utf8.ValidString(req.Replacement) || strings.ContainsRune(req.Replacement, 0) {
		writeErr(w, errors.New("invalid replacement"))
		return
	}
	ws, err := studioWorkspace(r.PathValue("slug"))
	if err != nil {
		writeErr(w, err)
		return
	}
	defer ws.Close()
	_, hash, err := studioReadFile(ws, req.File)
	if err != nil || hash != req.SHA256 {
		writeErr(w, errors.New("original file changed or is unavailable; generate a new proposal"))
		return
	}
	p, err := safeJoin(ws.Root, req.File)
	if err != nil {
		writeErr(w, err)
		return
	}
	before := runChecks(ws)
	if err := os.WriteFile(p, []byte(req.Replacement), 0o600); err != nil {
		writeErr(w, err)
		return
	}
	ws.Bytes = 0
	if err := ws.index(); err != nil {
		writeErr(w, err)
		return
	}
	after := runChecks(ws)
	// Refuse any increase in failing categories or failing-category findings.
	old := map[string]int{}
	for _, check := range before.Checks {
		if check.Status == "fail" {
			old[check.ID] = len(check.Items) + check.More + 1
		}
	}
	for _, check := range after.Checks {
		if check.Status == "fail" && len(check.Items)+check.More+1 > old[check.ID] {
			writeErr(w, errors.New("export blocked: static checks found increased failures in "+check.Title))
			return
		}
	}
	f, err := os.CreateTemp(ws.Dir, "jiv-reviewed-*.zip")
	if err != nil {
		writeErr(w, err)
		return
	}
	defer f.Close()
	if err := studioWriteZip(f, ws); err != nil {
		writeErr(w, err)
		return
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", "attachment; filename=rover-jiv-reviewed.zip")
	w.Header().Set("Cache-Control", "no-store")
	http.ServeContent(w, r, "rover-jiv-reviewed.zip", time.Now(), f)
}
