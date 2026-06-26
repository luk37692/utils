// svg2png converts an SVG file to a PNG written alongside the source.
//
// Usage: svg2png <path/to/file.svg>
//
// The output is named like the input with a .png extension, in the same
// directory as the source file.
//
// Rendering is done by resvg (https://github.com/linebender/resvg), whose
// platform binaries are embedded into this executable. The correct one is
// extracted to a per-user cache directory on first run and reused after, so
// the tool is self-contained and renders identically on Windows, Linux and
// macOS.
package main

import (
	"embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// resvgVersion is the upstream release the embedded binaries come from. It is
// part of the cache path so upgrading the bundle invalidates stale extracts.
const resvgVersion = "0.47.0"

//go:embed bin/*
var binaries embed.FS

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: svg2png <file.svg>")
		os.Exit(2)
	}

	if err := convert(os.Args[1]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func convert(src string) error {
	resvg, err := resvgBinary()
	if err != nil {
		return err
	}

	out := outputPath(src)
	cmd := exec.Command(resvg, src, out)
	cmd.Stderr = os.Stderr
	cmd.Stdout = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("render %q: %w", src, err)
	}

	fmt.Println(out)
	return nil
}

// outputPath returns src with its extension swapped for .png, keeping it in
// the same directory.
func outputPath(src string) string {
	return strings.TrimSuffix(src, filepath.Ext(src)) + ".png"
}

// embeddedName maps the current platform to the embedded binary filename.
func embeddedName() (string, error) {
	switch runtime.GOOS {
	case "linux":
		if runtime.GOARCH == "amd64" {
			return "resvg-linux-x86_64", nil
		}
	case "darwin":
		switch runtime.GOARCH {
		case "amd64":
			return "resvg-macos-x86_64", nil
		case "arm64":
			return "resvg-macos-aarch64", nil
		}
	case "windows":
		if runtime.GOARCH == "amd64" {
			return "resvg-win64.exe", nil
		}
	}
	return "", fmt.Errorf("unsupported platform %s/%s", runtime.GOOS, runtime.GOARCH)
}

// resvgBinary extracts the embedded resvg for this platform into a per-user
// cache directory (once) and returns its path.
func resvgBinary() (string, error) {
	name, err := embeddedName()
	if err != nil {
		return "", err
	}

	data, err := binaries.ReadFile("bin/" + name)
	if err != nil {
		return "", fmt.Errorf("read embedded binary: %w", err)
	}

	cache, err := os.UserCacheDir()
	if err != nil {
		cache = os.TempDir()
	}
	dir := filepath.Join(cache, "svg2png", resvgVersion)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create cache dir: %w", err)
	}
	dst := filepath.Join(dir, name)

	// Reuse a previously extracted copy if its size matches.
	if fi, err := os.Stat(dst); err == nil && fi.Size() == int64(len(data)) {
		return dst, nil
	}

	// Write atomically: temp file in the same dir, then rename.
	tmp, err := os.CreateTemp(dir, name+".*")
	if err != nil {
		return "", fmt.Errorf("create temp: %w", err)
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return "", fmt.Errorf("write binary: %w", err)
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return "", err
	}
	if err := os.Chmod(tmpName, 0o755); err != nil {
		os.Remove(tmpName)
		return "", err
	}
	if err := os.Rename(tmpName, dst); err != nil {
		os.Remove(tmpName)
		return "", fmt.Errorf("install binary: %w", err)
	}
	return dst, nil
}
