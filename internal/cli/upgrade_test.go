package cli

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestUpgrade(t *testing.T) {
	newBinary := []byte("#!/bin/sh\necho new\n")
	var archive bytes.Buffer
	gz := gzip.NewWriter(&archive)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "arpc", Mode: 0o755, Size: int64(len(newBinary))}); err != nil {
		t.Fatal(err)
	}
	tw.Write(newBinary)
	tw.Close()
	gz.Close()

	// A fake curl serves the release, so the test needs no network.
	release, bin := t.TempDir(), t.TempDir()
	asset := fmt.Sprintf("arpc_%s_%s.tar.gz", runtime.GOOS, runtime.GOARCH)
	write(t, filepath.Join(release, asset), archive.Bytes())
	write(t, filepath.Join(bin, "curl"), []byte("#!/bin/sh\n# curl -fsSL -o <file> <url>\ncp \"$FAKE_RELEASE/${4##*/}\" \"$3\"\n"))
	t.Setenv("FAKE_RELEASE", release)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	for _, tt := range []struct {
		name, sum string
		want      []byte
		fails     bool
	}{
		{name: "checksum mismatch keeps the old binary", sum: "bad", want: []byte("old"), fails: true},
		{name: "replaces the binary", sum: fmt.Sprintf("%x", sha256.Sum256(archive.Bytes())), want: newBinary},
	} {
		write(t, filepath.Join(release, "checksums.txt"), []byte(tt.sum+"  "+asset+"\n"))
		exe := filepath.Join(t.TempDir(), "arpc")
		write(t, exe, []byte("old"))

		err := upgrade(context.Background(), exe, io.Discard, io.Discard)
		if (err != nil) != tt.fails {
			t.Errorf("%s: err = %v", tt.name, err)
		}
		if got, _ := os.ReadFile(exe); !bytes.Equal(got, tt.want) {
			t.Errorf("%s: binary = %q", tt.name, got)
		}
	}
}

func TestUpgradeRejectsRenamedBinary(t *testing.T) {
	if err := upgrade(context.Background(), "/x/other", io.Discard, io.Discard); err == nil {
		t.Fatal("want error")
	}
}
