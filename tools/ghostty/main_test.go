package main

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"vivaterm/internal/terminal/native"
)

func TestStage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "library") }))
	defer server.Close()
	file := native.File{Name: "test.so", URL: server.URL, SHA256: "invalid"}
	dst := filepath.Join(t.TempDir(), file.Name)
	if stage(file, dst) == nil {
		t.Fatal("accepted bad checksum")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("bad download was installed")
	}
	file.SHA256 = fmt.Sprintf("%x", sha256.Sum256([]byte("library")))
	if err := stage(file, dst); err != nil {
		t.Fatal(err)
	}
	server.Close()
	if err := stage(file, dst); err != nil {
		t.Fatal(err)
	}
}
