package skills

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func makeSkillZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestGetAndUpdateSkill(t *testing.T) {
	dir := t.TempDir()
	raw := "---\nname: castai\ndescription: Inspect Cast AI clusters.\n---\n\n# Cast AI\n\nRead-only by default.\n"
	z := makeSkillZip(t, map[string]string{
		"castai/SKILL.md":  raw,
		"castai/helper.sh": "#!/bin/sh\necho hi\n",
		"castai/notes.txt": "extra",
	})
	if _, err := InstallZip(dir, z); err != nil {
		t.Fatalf("InstallZip: %v", err)
	}

	got, err := Get(dir, "castai")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Key != "castai" || got.Name != "castai" {
		t.Fatalf("got key/name = %q/%q", got.Key, got.Name)
	}
	if got.Description != "Inspect Cast AI clusters." {
		t.Fatalf("description = %q", got.Description)
	}
	if got.Content != raw {
		t.Fatalf("content mismatch:\ngot:  %q\nwant: %q", got.Content, raw)
	}
	if wantFiles := []string{"helper.sh", "notes.txt"}; !reflect.DeepEqual(got.Files, wantFiles) {
		t.Fatalf("files = %v, want %v", got.Files, wantFiles)
	}

	updatedRaw := "---\nname: Cast AI Updated\ndescription: Updated description.\n---\n\n# Updated Body\n"
	updated, err := Update(dir, "castai", updatedRaw)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Key != "castai" {
		t.Fatalf("key changed after update: %q", updated.Key)
	}
	if updated.Name != "Cast AI Updated" || updated.Description != "Updated description." {
		t.Fatalf("parsed front-matter = %q / %q", updated.Name, updated.Description)
	}
	if updated.Body != "# Updated Body" {
		t.Fatalf("body = %q", updated.Body)
	}
	if updated.Content != updatedRaw {
		t.Fatalf("updated content mismatch")
	}

	// Supporting files remain intact after SKILL.md update.
	if _, err := os.Stat(filepath.Join(dir, "castai", "helper.sh")); err != nil {
		t.Fatalf("supporting file lost after update: %v", err)
	}
}

func TestGetUpdateDeleteErrors(t *testing.T) {
	dir := t.TempDir()
	// Create a valid skill so we can test empty-content error on an existing key.
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "demo", "SKILL.md"), []byte("# Demo\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		fn   func() error
		want error
	}{
		{name: "get invalid key", fn: func() error { _, err := Get(dir, "../etc"); return err }, want: ErrInvalidKey},
		{name: "get missing", fn: func() error { _, err := Get(dir, "missing"); return err }, want: ErrNotFound},
		{name: "update invalid key", fn: func() error { _, err := Update(dir, "../etc", "x"); return err }, want: ErrInvalidKey},
		{name: "update empty", fn: func() error { _, err := Update(dir, "demo", "   \n\t "); return err }, want: ErrEmptyContent},
		{name: "update missing", fn: func() error { _, err := Update(dir, "missing", "# hi"); return err }, want: ErrNotFound},
		{name: "delete invalid key", fn: func() error { return Delete(dir, "../etc") }, want: ErrInvalidKey},
		{name: "delete missing", fn: func() error { return Delete(dir, "missing") }, want: ErrNotFound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.fn()
			if !errors.Is(err, tc.want) {
				t.Fatalf("got err = %v, want %v", err, tc.want)
			}
		})
	}
}
