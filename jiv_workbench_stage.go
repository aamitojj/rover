package main

import (
	"errors"
	"net/http"
)

func apiWorkbenchStage(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Manifest  string          `json:"manifest"`
		Edits     []workbenchEdit `json:"edits"`
		Confirmed bool            `json:"confirmed"`
	}
	if err := readJSON(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	if !req.Confirmed || len(req.Edits) == 0 || len(req.Edits) > 8 {
		writeErr(w, errors.New("review and confirm between one and eight changes first"))
		return
	}
	slug := r.PathValue("slug")
	j := newJob("Jiv Workbench staging", func(j *Job) error {
		ws, err := studioWorkspace(slug)
		if err != nil {
			return err
		}
		defer ws.Close()
		manifest, err := workbenchManifest(ws)
		if err != nil || manifest != req.Manifest {
			return errors.New("project snapshot changed; regenerate the proposal")
		}
		before := runChecks(ws)
		if err := workbenchApply(ws, req.Edits); err != nil {
			return err
		}
		if err := workbenchGate(before, runChecks(ws)); err != nil {
			return err
		}
		ws.draft = true
		return saveDraft(j, slug, ws)
	})
	writeJSON(w, 200, map[string]any{"job": j.ID})
}
