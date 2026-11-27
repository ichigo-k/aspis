// Package release holds tests for the release files (install.sh).
package release

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const ver = "1.2.3"

// fakeRelease writes <dir>/v1.2.3/{checksums.txt, <tool>_1.2.3_<os>_<arch>.tar.gz}.
// When badSum is set the checksum line does not match the file.
func fakeRelease(t *testing.T, tools []string, osName, arch string, badSum bool) string {
	t.Helper()
	root := t.TempDir()
	rel := filepath.Join(root, "v"+ver)
	if err := os.MkdirAll(rel, 0o755); err != nil {
		t.Fatal(err)
	}
	var sums strings.Builder
	for _, tool := range tools {
		var buf bytes.Buffer
		gz := gzip.NewWriter(&buf)
		tw := tar.NewWriter(gz)
		body := []byte("#!/bin/sh\necho " + tool + "\n")
		_ = tw.WriteHeader(&tar.Header{Name: tool, Mode: 0o755, Size: int64(len(body))})
		_, _ = tw.Write(body)
		_ = tw.Close()
		_ = gz.Close()
		name := fmt.Sprintf("%s_%s_%s_%s.tar.gz", tool, ver, osName, arch)
		if err := os.WriteFile(filepath.Join(rel, name), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(buf.Bytes())
		h := hex.EncodeToString(sum[:])
		if badSum {
			h = strings.Repeat("0", 64)
		}
		fmt.Fprintf(&sums, "%s  %s\n", h, name)
	}
	if err := os.WriteFile(filepath.Join(rel, "checksums.txt"), []byte(sums.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// runInstall runs install.sh with a fake uname and a local release dir.
// It returns the install dir, the combined output and the run error.
func runInstall(t *testing.T, unameS, unameM, relRoot string, args ...string) (string, string, error) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("install.sh is for Linux and Mac; Windows has install.ps1")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh on this machine")
	}
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("no curl on this machine")
	}
	script, err := filepath.Abs(filepath.Join("..", "..", "install.sh"))
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	uname := fmt.Sprintf("#!/bin/sh\ncase \"$1\" in -s) echo %s;; -m) echo %s;; *) echo %s;; esac\n", unameS, unameM, unameS)
	if err := os.WriteFile(filepath.Join(bin, "uname"), []byte(uname), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "out")
	cmd := exec.Command(sh, append([]string{script}, args...)...)
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"ASPIS_VERSION=v"+ver,
		"ASPIS_DOWNLOAD_BASE=file://"+prefix()+filepath.ToSlash(relRoot),
		"ASPIS_INSTALL_DIR="+out,
	)
	b, err := cmd.CombinedOutput()
	return out, string(b), err
}

// prefix makes file:// + path valid: "/" for unix paths, "/" before C:/ on Windows.
func prefix() string {
	if runtime.GOOS == "windows" {
		return "/"
	}
	return ""
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func TestInstallDetectsOSAndArch(t *testing.T) {
	cases := []struct{ s, m, os, arch string }{
		{"Linux", "x86_64", "linux", "amd64"},
		{"Linux", "aarch64", "linux", "arm64"},
		{"Darwin", "arm64", "darwin", "arm64"},
		{"Darwin", "x86_64", "darwin", "amd64"},
	}
	for _, c := range cases {
		t.Run(c.s+"_"+c.m, func(t *testing.T) {
			root := fakeRelease(t, []string{"asp"}, c.os, c.arch, false)
			dir, out, err := runInstall(t, c.s, c.m, root)
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if !exists(filepath.Join(dir, "asp")) {
				t.Fatalf("asp not installed\n%s", out)
			}
		})
	}
}

func TestInstallRejectsUnknownSystem(t *testing.T) {
	root := fakeRelease(t, []string{"asp"}, "linux", "amd64", false)
	for _, c := range [][2]string{{"FreeBSD", "x86_64"}, {"Linux", "riscv64"}} {
		dir, out, err := runInstall(t, c[0], c[1], root)
		if err == nil || !strings.Contains(out, "unsupported") {
			t.Fatalf("%v: want 'unsupported' failure, got %v\n%s", c, err, out)
		}
		if exists(filepath.Join(dir, "asp")) {
			t.Fatal("installed anyway")
		}
	}
}

func TestInstallRefusesBadChecksum(t *testing.T) {
	root := fakeRelease(t, []string{"asp"}, "linux", "amd64", true)
	dir, out, err := runInstall(t, "Linux", "x86_64", root)
	if err == nil || !strings.Contains(out, "checksum mismatch") {
		t.Fatalf("want checksum failure, got %v\n%s", err, out)
	}
	if exists(filepath.Join(dir, "asp")) {
		t.Fatal("binary installed despite bad checksum")
	}
}

func TestInstallServerAndBoth(t *testing.T) {
	root := fakeRelease(t, []string{"asp", "aspd"}, "linux", "amd64", false)
	dir, out, err := runInstall(t, "Linux", "x86_64", root, "--server")
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if !exists(filepath.Join(dir, "aspd")) || exists(filepath.Join(dir, "asp")) {
		t.Fatalf("--server must install only aspd\n%s", out)
	}
	dir, out, err = runInstall(t, "Linux", "x86_64", root, "--both")
	if err != nil || !exists(filepath.Join(dir, "asp")) || !exists(filepath.Join(dir, "aspd")) {
		t.Fatalf("--both must install both: %v\n%s", err, out)
	}
}

func TestInstallUnknownOption(t *testing.T) {
	root := fakeRelease(t, []string{"asp"}, "linux", "amd64", false)
	if _, _, err := runInstall(t, "Linux", "x86_64", root, "--bogus"); err == nil {
		t.Fatal("want failure")
	}
}
