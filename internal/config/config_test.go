package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sub")
	if got := Load(dir); *got != *Default() {
		t.Fatalf("without a file: %+v", got)
	}
	s := Default()
	s.StatusBar, s.X, s.Width, s.Height, s.Maximized = false, 40, 800, 600, true
	if err := s.Save(dir); err != nil {
		t.Fatal(err)
	}
	if got := Load(dir); *got != *s {
		t.Fatalf("got %+v, want %+v", got, s)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{broken"), 0o600)
	if got := Load(dir); *got != *Default() {
		t.Fatalf("with a broken file: %+v", got)
	}
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"width":640}`), 0o600)
	if got := Load(dir); !got.StatusBar || got.Width != 640 {
		t.Fatalf("with a partial file: %+v", got)
	}
}
