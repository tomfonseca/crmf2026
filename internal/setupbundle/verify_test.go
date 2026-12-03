package setupbundle

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func fixture() (fstest.MapFS, []Entry) {
	source := fstest.MapFS{}
	var pins []Entry
	for _, name := range Names() {
		data := []byte("public synthetic worker bytes: " + name)
		digest := sha256.Sum256(data)
		source[name] = &fstest.MapFile{Data: data, Mode: 0600}
		pins = append(pins, Entry{name, int64(len(data)), hex.EncodeToString(digest[:])})
	}
	return source, pins
}

func TestVerify(t *testing.T) {
	source, pins := fixture()
	r, err := Verify(source, pins)
	if err != nil || r.Files != 8 || r.Bytes == 0 || len(r.SHA256) != 64 {
		t.Fatalf("valid bundle: %+v %v", r, err)
	}
	for i, j := 0, len(pins)-1; i < j; i, j = i+1, j-1 {
		pins[i], pins[j] = pins[j], pins[i]
	}
	r2, err := Verify(source, pins)
	if err != nil || r2 != r {
		t.Fatal("descriptor ordering affected fingerprint")
	}
	names := Names()
	names[0] = "other"
	if Names()[0] != "CRMF-Setup-WPF-worker.exe" {
		t.Fatal("accepted names mutable")
	}
}

func TestEveryFileAndPinIsRequired(t *testing.T) {
	for _, name := range Names() {
		for _, change := range []string{"missing", "corrupt", "append", "directory", "symlink", "wrong-size", "wrong-hash", "upper-hash"} {
			t.Run(name+"/"+change, func(t *testing.T) {
				source, pins := fixture()
				switch change {
				case "missing":
					delete(source, name)
				case "corrupt":
					source[name].Data[0] ^= 1
				case "append":
					source[name].Data = append(source[name].Data, 0)
				case "directory":
					source[name].Mode = fs.ModeDir | 0700
				case "symlink":
					source[name].Mode = fs.ModeSymlink | 0700
				default:
					for i := range pins {
						if pins[i].Name == name {
							switch change {
							case "wrong-size":
								pins[i].Size++
							case "wrong-hash":
								pins[i].SHA256 = strings.Repeat("0", 64)
							case "upper-hash":
								pins[i].SHA256 = strings.ToUpper(pins[i].SHA256)
							}
						}
					}
				}
				r, err := Verify(source, pins)
				if !errors.Is(err, ErrBundle) || r != (Report{}) {
					t.Fatalf("partial/invalid accepted: %+v %v", r, err)
				}
			})
		}
	}
}

func TestRejectDescriptorAndExtraFiles(t *testing.T) {
	for _, kind := range []string{"nil-fs", "nil-pins", "extra-pin", "duplicate", "path", "case", "ads", "size-zero", "size-negative", "file-limit", "total-limit", "hash-short", "hash-large", "hash-invalid", "extra-file", "extra-folder", "external-config"} {
		t.Run(kind, func(t *testing.T) {
			source, pins := fixture()
			switch kind {
			case "nil-fs":
				source = nil
			case "nil-pins":
				pins = nil
			case "extra-pin":
				pins = append(pins, pins[0])
			case "duplicate":
				pins[1] = pins[0]
			case "path":
				pins[0].Name = "../CRMF-Setup-WPF-worker.exe"
			case "case":
				pins[0].Name = strings.ToUpper(pins[0].Name)
			case "ads":
				pins[0].Name += ".config:payload"
			case "size-zero":
				pins[0].Size = 0
			case "size-negative":
				pins[0].Size = -1
			case "file-limit":
				pins[0].Size = MaxFile + 1
			case "total-limit":
				for i := range pins {
					pins[i].Size = MaxFile
				}
			case "hash-short":
				pins[0].SHA256 = "0"
			case "hash-large":
				pins[0].SHA256 = strings.Repeat("0", 4096)
			case "hash-invalid":
				pins[0].SHA256 = strings.Repeat("z", 64)
			case "extra-file":
				source["unexpected.dll"] = &fstest.MapFile{Data: []byte("synthetic")}
			case "extra-folder":
				source["other"] = &fstest.MapFile{Mode: fs.ModeDir | 0700}
			case "external-config":
				source["CRMF-Setup-WPF-worker.exe.config.local"] = &fstest.MapFile{Data: []byte("synthetic")}
			}
			r, err := Verify(source, pins)
			if err == nil || r != (Report{}) {
				t.Fatalf("accepted %s", kind)
			}
		})
	}
}

type faultyFS struct {
	fs.FS
	target string
	data   []byte
	broken bool
}

type faultyFile struct {
	fs.File
	reader io.Reader
	broken bool
}

func (f faultyFile) Read(p []byte) (int, error) {
	if f.broken {
		return 0, errors.New("synthetic read failure")
	}
	return f.reader.Read(p)
}

func (f faultyFS) Open(name string) (fs.File, error) {
	file, err := f.FS.Open(name)
	if err != nil || name != f.target {
		return file, err
	}
	return faultyFile{File: file, reader: bytes.NewReader(f.data), broken: f.broken}, nil
}

func TestLateReadFailureNeverReturnsPartialReport(t *testing.T) {
	for _, mode := range []string{"read-error", "truncated", "growing"} {
		t.Run(mode, func(t *testing.T) {
			source, pins := fixture()
			names := Names()
			target := names[len(names)-1]
			data := append([]byte(nil), source[target].Data...)
			if mode == "truncated" {
				data = data[:len(data)-1]
			}
			if mode == "growing" {
				data = append(data, 0)
			}
			wrapped := faultyFS{FS: source, target: target, data: data, broken: mode == "read-error"}
			report, err := Verify(wrapped, pins)
			if !errors.Is(err, ErrBundle) || report != (Report{}) {
				t.Fatal("late failure returned partial report")
			}
		})
	}
}

func FuzzDescriptor(f *testing.F) {
	f.Add("CRMF-Setup-WPF-worker.exe", int64(1), strings.Repeat("0", 64))
	f.Add("../outside", int64(-1), "invalid")
	f.Fuzz(func(t *testing.T, name string, size int64, digest string) {
		source, pins := fixture()
		pins[0] = Entry{name, size, digest}
		r, err := Verify(source, pins)
		if err != nil && r != (Report{}) {
			t.Fatal("partial report on failure")
		}
	})
}
