package main

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A restore creates a new ZIP, never overwrites a project or deploys it.
func localBackupPath(dir, name string) (string, error) {
	if name != filepath.Base(name) || strings.ContainsAny(name, "\\/:") ||
		(!strings.HasPrefix(name, "rover-backup-") && !strings.HasPrefix(name, "dilreet-backup-")) ||
		!strings.HasSuffix(name, ".zip") {
		return "", errors.New("choose a saved backup ZIP")
	}
	p := filepath.Join(dir, name)
	info, err := os.Lstat(p)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("backup is not a regular file")
	}
	return p, nil
}

// Reject paths that are ambiguous even on a case-insensitive Windows disk.
func restorePathOK(s string) bool {
	if s == "" || strings.ContainsAny(s, "\\:\x00<>|?*\"") {
		return false
	}
	for _, part := range strings.Split(s, "/") {
		if part == "" || part == "." || part == ".." || strings.TrimRight(part, " .") != part {
			return false
		}
		base := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" ||
			(len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9') {
			return false
		}
		for _, r := range part {
			if r < 32 {
				return false
			}
		}
	}
	return true
}

func backupProjectFolders(z *zip.Reader) []string {
	seen := map[string]bool{}
	for _, f := range z.File {
		parts := strings.SplitN(f.Name, "/", 4)
		if len(parts) == 4 && parts[0] == "projects" && parts[2] == "current" && restorePathOK(parts[1]) && f.Mode().IsRegular() {
			seen[parts[1]] = true
		}
	}
	out := make([]string, 0, len(seen))
	for folder := range seen {
		out = append(out, folder)
	}
	sort.Strings(out)
	return out
}

func exportBackupProject(archive, folder, outputDir string) (string, error) {
	if !restorePathOK(folder) || strings.Contains(folder, "/") {
		return "", errors.New("invalid project folder")
	}
	z, err := zip.OpenReader(archive)
	if err != nil {
		return "", err
	}
	defer z.Close()
	prefix := "projects/" + folder + "/current/"
	var entries []*zip.File
	seen := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, prefix) || f.FileInfo().IsDir() {
			continue
		}
		rel := strings.TrimPrefix(f.Name, prefix)
		key := strings.ToLower(rel)
		if !f.Mode().IsRegular() || !restorePathOK(rel) || seen[key] {
			return "", fmt.Errorf("unsafe or duplicate backup entry: %q", rel)
		}
		if len(entries) >= maxSiteFiles || f.UncompressedSize64 > uint64(maxSiteBytes)-total {
			return "", errors.New("backup project exceeds upload limits")
		}
		seen[key], total = true, total+f.UncompressedSize64
		entries = append(entries, f)
	}
	if len(entries) == 0 {
		return "", errors.New("no current project files in this backup")
	}
	for _, f := range entries {
		rel := strings.ToLower(strings.TrimPrefix(f.Name, prefix))
		for i := strings.LastIndex(rel, "/"); i >= 0; i = strings.LastIndex(rel, "/") {
			rel = rel[:i]
			if seen[rel] {
				return "", errors.New("backup has a file/directory collision")
			}
		}
	}
	out, err := os.CreateTemp(outputDir, "rover-restore-*.zip")
	if err != nil {
		return "", err
	}
	ok := false
	defer func() {
		if !ok {
			out.Close()
			os.Remove(out.Name())
		}
	}()
	w := zip.NewWriter(out)
	for _, f := range entries {
		dst, err := w.Create(strings.TrimPrefix(f.Name, prefix))
		if err != nil {
			return "", err
		}
		src, err := f.Open()
		if err != nil {
			return "", err
		}
		n, err := io.Copy(dst, io.LimitReader(src, int64(f.UncompressedSize64)+1))
		closeErr := src.Close()
		if err != nil {
			return "", err
		}
		if closeErr != nil {
			return "", closeErr
		}
		if n != int64(f.UncompressedSize64) {
			return "", errors.New("backup entry has an unexpected size")
		}
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	if err := out.Sync(); err != nil {
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	ok = true
	return out.Name(), nil
}

func registerBackupRestoreRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/backup/inspect", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		if err := readJSON(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		c := snapshotConfig()
		p, err := localBackupPath(backupSettings(&c).Dir, req.Name)
		if err != nil {
			writeErr(w, err)
			return
		}
		z, err := zip.OpenReader(p)
		if err != nil {
			writeErr(w, err)
			return
		}
		defer z.Close()
		writeJSON(w, 200, map[string]any{"projects": backupProjectFolders(&z.Reader)})
	})
	mux.HandleFunc("POST /api/backup/restore-export", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name   string `json:"name"`
			Folder string `json:"folder"`
		}
		if err := readJSON(r, &req); err != nil {
			writeErr(w, err)
			return
		}
		c := snapshotConfig()
		dir := backupSettings(&c).Dir
		p, err := localBackupPath(dir, req.Name)
		if err != nil {
			writeErr(w, err)
			return
		}
		j := newJob("backup restore export", func(j *Job) error {
			j.Logf("Validating backup and exporting project files ...")
			out, err := exportBackupProject(p, req.Folder, dir)
			if err != nil {
				return err
			}
			j.Logf("Restore ZIP saved: %s", out)
			j.Logf("Import this ZIP through Add new project or the existing project's deployment screen. No website has been changed.")
			j.SetResult(map[string]any{"file": out})
			return nil
		})
		writeJSON(w, 200, map[string]any{"job": j.ID})
	})
}
