package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/dkr290/agenticgo/internal/logger"
	"github.com/dkr290/agenticgo/internal/skills"
)

func seedLibrarySkill(t *testing.T, s *Server, key, content string) {
	t.Helper()
	lib, err := s.agents.SkillsLibraryDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(lib, key)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillGetUpdateDeleteRoutes(t *testing.T) {
	s, _ := newAgentServer(t, nil)
	s.log = logger.Nop()
	mux := newTestAPI(t, s.registerSkillRoutes)

	initial := "---\nname: castai\ndescription: Original desc.\n---\n\n# Original\n"
	seedLibrarySkill(t, s, "castai", initial)

	// GET /api/skills/castai returns raw content and parsed metadata.
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/skills/castai", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var det skills.SkillDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &det); err != nil {
		t.Fatal(err)
	}
	if det.Key != "castai" || det.Description != "Original desc." || det.Content != initial {
		t.Fatalf("unexpected detail: %+v", det)
	}

	// PUT /api/skills/castai updates SKILL.md and returns refreshed metadata.
	updated := "---\nname: castai\ndescription: Edited desc.\n---\n\n# Edited\n"
	body, _ := json.Marshal(map[string]string{"content": updated})
	req := httptest.NewRequest(http.MethodPut, "/api/skills/castai", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var got skills.SkillDetail
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Description != "Edited desc." || got.Body != "# Edited" || got.Content != updated {
		t.Fatalf("unexpected updated detail: %+v", got)
	}

	// Blank content is rejected with 400.
	blankBody, _ := json.Marshal(map[string]string{"content": "   "})
	req = httptest.NewRequest(http.MethodPut, "/api/skills/castai", bytes.NewReader(blankBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("PUT blank status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}

	// Missing skill returns 404 on GET, PUT, DELETE.
	for _, tc := range []struct {
		method string
		body   []byte
	}{
		{http.MethodGet, nil},
		{http.MethodPut, body},
		{http.MethodDelete, nil},
	} {
		var r *http.Request
		if tc.body != nil {
			r = httptest.NewRequest(tc.method, "/api/skills/does-not-exist", bytes.NewReader(tc.body))
			r.Header.Set("Content-Type", "application/json")
		} else {
			r = httptest.NewRequest(tc.method, "/api/skills/does-not-exist", nil)
		}
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s missing skill status = %d, want 404 (body=%s)", tc.method, rec.Code, rec.Body.String())
		}
	}

	// Invalid key returns 400.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/skills/INVALID_KEY", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET invalid key status = %d, want 400 (body=%s)", rec.Code, rec.Body.String())
	}

	// DELETE /api/skills/castai removes it.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/skills/castai", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d, body = %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/skills/castai", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET after DELETE status = %d, want 404", rec.Code)
	}
}
