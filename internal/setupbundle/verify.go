// Package setupbundle verifies the closed set of embedded WPF worker bytes.
// Integrity is not publisher trust, staging custody, elevation or launch authority.
// It deliberately has no extraction, process, network or installed-state API.
package setupbundle

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
)

const (
	MaxFile  = 64 << 20
	MaxTotal = 128 << 20
)

var ErrBundle = errors.New("setup bundle unconfirmed; preserve original artifacts")

// Names is returned as a value so a caller cannot change the accepted set.
func Names() [8]string {
	return [8]string{"CRMF-Setup-WPF-worker.exe", "CRMF-Setup-WPF-worker.exe.config", "Wpf.Ui.dll", "Wpf.Ui.Abstractions.dll", "System.Memory.dll", "System.Buffers.dll", "System.Numerics.Vectors.dll", "System.Runtime.CompilerServices.Unsafe.dll"}
}

// Entry pins are compiled into the native inspector, never accepted from argv,
// the environment, an adjacent manifest/configuration or a download.
type Entry struct {
	Name   string
	Size   int64
	SHA256 string
}

type Report struct {
	Files  int    `json:"files"`
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"bundle_sha256"`
}

// Verify is bounded and all-or-nothing. The FS must be the embedded payload root.
// No external filename or partial success is returned, even on a late failure.
func Verify(source fs.FS, pins []Entry) (Report, error) {
	var zero Report
	names := Names()
	if source == nil || len(pins) != len(names) {
		return zero, ErrBundle
	}
	byName := make(map[string]Entry, len(names))
	var total int64
	for _, pin := range pins {
		known := false
		for _, name := range names {
			if pin.Name == name {
				known = true
				break
			}
		}
		if len(pin.SHA256) != 2*sha256.Size {
			return zero, ErrBundle
		}
		hash, err := hex.DecodeString(pin.SHA256)
		_, duplicate := byName[pin.Name]
		if !known || duplicate || pin.Size <= 0 || pin.Size > MaxFile || err != nil || len(hash) != sha256.Size || hex.EncodeToString(hash) != pin.SHA256 {
			return zero, ErrBundle
		}
		total += pin.Size
		if total > MaxTotal {
			return zero, ErrBundle
		}
		byName[pin.Name] = pin
	}
	if !closedDirectory(source, len(names)) {
		return zero, ErrBundle
	}
	fingerprint := sha256.New()
	_, _ = io.WriteString(fingerprint, "CRMF-WPF-EMBEDDED-BUNDLE/v1\x00")
	for _, name := range names {
		pin := byName[name]
		if !verifyFile(source, pin) {
			return zero, ErrBundle
		}
		_, _ = fmt.Fprintf(fingerprint, "%s\x00%d\x00%s\n", name, pin.Size, pin.SHA256)
	}
	return Report{Files: len(names), Bytes: total, SHA256: hex.EncodeToString(fingerprint.Sum(nil))}, nil
}

func closedDirectory(source fs.FS, count int) bool {
	root, err := source.Open(".")
	if err != nil {
		return false
	}
	defer root.Close()
	dir, ok := root.(fs.ReadDirFile)
	if !ok {
		return false
	}
	entries, err := dir.ReadDir(count + 1)
	if err != nil && err != io.EOF || len(entries) != count {
		return false
	}
	allowed := make(map[string]bool, count)
	for _, name := range Names() {
		allowed[name] = true
	}
	for _, entry := range entries {
		if !allowed[entry.Name()] || !entry.Type().IsRegular() {
			return false
		}
		delete(allowed, entry.Name())
	}
	return len(allowed) == 0
}

func verifyFile(source fs.FS, pin Entry) bool {
	file, err := source.Open(pin.Name)
	if err != nil {
		return false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() != pin.Size {
		return false
	}
	digest := sha256.New()
	// LimitReader also rejects an FS whose Stat lies or whose bytes grow.
	count, err := io.Copy(digest, io.LimitReader(file, pin.Size+1))
	return err == nil && count == pin.Size && hex.EncodeToString(digest.Sum(nil)) == pin.SHA256
}
