package main

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/pkg/sftp"
)

func TestUpload(t *testing.T) {
	a, b := net.Pipe()
	srv := sftp.NewRequestServer(a, sftp.InMemHandler())
	go func() { _ = srv.Serve() }()
	t.Cleanup(func() { srv.Close() })
	c, err := sftp.NewClientPipe(b, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })

	src := t.TempDir()
	write := func(name, s string) {
		p := filepath.Join(src, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name, want string) {
		t.Helper()
		f, err := c.Open(name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		got, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	write("index.html", "page")
	write("data/runs/a.json", "a longer first version")
	if n, size, err := upload(c, src, "webroots/x/"); err != nil || n != 2 || size != 26 {
		t.Fatalf("upload = %d, %d, %v; want 2, 26, nil", n, size, err)
	}
	check("webroots/x/index.html", "page")
	check("webroots/x/data/runs/a.json", "a longer first version")

	// A shorter file must replace the old one, not overwrite its start.
	write("data/runs/a.json", "short")
	if _, _, err := upload(c, src, "webroots/x/"); err != nil {
		t.Fatal(err)
	}
	check("webroots/x/data/runs/a.json", "short")
}
