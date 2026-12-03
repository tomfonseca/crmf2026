package setupstage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/crmf/crmf/internal/setupbundle"
)

const syntheticConfig = `<?xml version="1.0" encoding="utf-8"?>
<configuration>
  <startup><supportedRuntime version="v4.0" sku=".NETFramework,Version=v4.7.2"/></startup>
  <runtime><AppContextSwitchOverrides value="Switch.System.Windows.DoNotScaleForDpiChanges=false"/></runtime>
</configuration>
`

func payloadFixture() (fstest.MapFS, []setupbundle.Entry) {
	files := fstest.MapFS{}
	var pins []setupbundle.Entry
	for _, name := range setupbundle.Names() {
		data := []byte("public synthetic fixture " + name)
		if name == setupbundle.Names()[1] {
			data = []byte(syntheticConfig)
		}
		hash := sha256.Sum256(data)
		files[name] = &fstest.MapFile{Data: data}
		pins = append(pins, setupbundle.Entry{Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(hash[:])})
	}
	return files, pins
}

type fakeStore struct {
	files                  map[string][]byte
	events                 []string
	fail                   string
	writes, starts, closes int
	process                child
	startError             error
	onEvidence             func(string)
}

func (s *fakeStore) event(name string) error {
	s.events = append(s.events, name)
	if name == s.fail {
		return ErrStage
	}
	return nil
}
func (s *fakeStore) evidence(name string, data []byte) error {
	if s.onEvidence != nil {
		s.onEvidence(name)
	}
	if err := s.event(name); err != nil {
		return err
	}
	if _, exists := s.files[name]; exists {
		return ErrStage
	}
	s.files[name] = append([]byte(nil), data...)
	return nil
}
func (s *fakeStore) write(_ context.Context, pin setupbundle.Entry, r io.Reader) error {
	index := s.writes
	s.writes++
	if err := s.event(fmt.Sprintf("write-%d", index)); err != nil {
		return err
	}
	if _, exists := s.files[pin.Name]; exists {
		return ErrStage
	}
	data, err := io.ReadAll(io.LimitReader(r, pin.Size+1))
	if err != nil {
		return err
	}
	s.files[pin.Name] = data
	hash := sha256.Sum256(data)
	if int64(len(data)) != pin.Size || hex.EncodeToString(hash[:]) != pin.SHA256 {
		return ErrStage
	}
	return nil
}
func (s *fakeStore) seal([]setupbundle.Entry) error       { return s.event("seal") }
func (s *fakeStore) start(context.Context) (child, error) { s.starts++; return s.process, s.startError }
func (s *fakeStore) close() error                         { s.closes++; return nil }
func fake() *fakeStore                                    { return &fakeStore{files: map[string][]byte{}} }
func ready(t *testing.T, s *fakeStore) *Lease {
	t.Helper()
	source, pins := payloadFixture()
	l, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return s, nil })
	if err != nil || l == nil {
		t.Fatal("prepare", err)
	}
	return l
}

type fakeChild struct {
	done    chan struct{}
	exit    uint32
	failure error
	closed  bool
}

func (p *fakeChild) wait() (uint32, error) { <-p.done; return p.exit, p.failure }
func (p *fakeChild) close() error          { p.closed = true; return nil }
func exited() *fakeChild                   { done := make(chan struct{}); close(done); return &fakeChild{done: done} }

func TestPrepareOrderAndNoWorker(t *testing.T) {
	s := fake()
	l := ready(t, s)
	if s.starts != 0 || s.closes != 0 || s.events[0] != "stage-intent.json" || s.events[len(s.events)-2] != "seal" || s.events[len(s.events)-1] != "stage-sealed.json" {
		t.Fatal("bad stage order", s.events)
	}
	if err := l.Close(); err != nil || s.closes != 1 || len(s.files) != 10 {
		t.Fatal("close removed evidence or failed")
	}
	if l.Close() != nil || s.closes != 1 || l.Run(context.Background()) == nil {
		t.Fatal("closed lease reused")
	}
}

func TestEveryPrepareFailurePreservesAndNeverStarts(t *testing.T) {
	failures := []string{"stage-intent.json", "seal", "stage-sealed.json"}
	for i := 0; i < 8; i++ {
		failures = append(failures, fmt.Sprintf("write-%d", i))
	}
	for _, failure := range failures {
		t.Run(failure, func(t *testing.T) {
			s := fake()
			s.fail = failure
			source, pins := payloadFixture()
			l, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) { return s, nil })
			if !errors.Is(err, ErrStage) || l != nil || s.starts != 0 || s.closes != 1 {
				t.Fatal("failure admitted a worker or lost handle cleanup")
			}
			if failure != "stage-intent.json" && s.files["stage-intent.json"] == nil {
				t.Fatal("intent removed")
			}
		})
	}
}

func TestAdmissionBeforeFilesystemEffects(t *testing.T) {
	for _, kind := range []string{"cancelled", "bad-config", "corrupt", "extra", "nil-context"} {
		t.Run(kind, func(t *testing.T) {
			source, pins := payloadFixture()
			ctx := context.Background()
			called := false
			switch kind {
			case "cancelled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "nil-context":
				ctx = nil
			case "bad-config":
				source[setupbundle.Names()[1]].Data = []byte("synthetic config change")
				hash := sha256.Sum256(source[setupbundle.Names()[1]].Data)
				pins[1].SHA256 = hex.EncodeToString(hash[:])
				pins[1].Size = int64(len(source[setupbundle.Names()[1]].Data))
			case "corrupt":
				source[setupbundle.Names()[0]].Data[0] ^= 1
			case "extra":
				source["extra.dll"] = &fstest.MapFile{Data: []byte("synthetic")}
			}
			l, err := prepare(ctx, source, pins, func(setupbundle.Report) (store, error) { called = true; return fake(), nil })
			if err == nil || l != nil || called {
				t.Fatal("effects before admission")
			}
		})
	}
	for _, withStore := range []bool{false, true} {
		s := fake()
		source, pins := payloadFixture()
		_, err := prepare(context.Background(), source, pins, func(setupbundle.Report) (store, error) {
			if withStore {
				return s, ErrStage
			}
			return nil, nil
		})
		if err == nil || withStore && s.closes != 1 {
			t.Fatal("invalid factory accepted")
		}
	}
}

func TestSingleHandoffAndResult(t *testing.T) {
	for _, code := range []uint32{0, 1, 23, 259, 0xffffffff} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			s := fake()
			process := exited()
			process.exit = code
			s.process = process
			l := ready(t, s)
			err := l.Run(context.Background())
			if (err == nil) != (code == 0) || !process.closed || s.starts != 1 || s.files["handoff-intent.json"] == nil || s.files["handoff-result.json"] == nil {
				t.Fatal("handoff/result unconfirmed")
			}
			if l.Run(context.Background()) == nil || s.starts != 1 {
				t.Fatal("handoff retried")
			}
			if l.Close() != nil {
				t.Fatal("confirmed exit did not release handles")
			}
		})
	}
}

func TestStartAndEvidenceFailureDoNotRetry(t *testing.T) {
	for _, kind := range []string{"intent", "start", "nil-child", "result"} {
		t.Run(kind, func(t *testing.T) {
			s := fake()
			l := ready(t, s)
			switch kind {
			case "intent":
				s.fail = "handoff-intent.json"
			case "start":
				s.startError = ErrStage
			case "nil-child":
			case "result":
				s.process = exited()
				s.fail = "handoff-result.json"
			}
			if l.Run(context.Background()) == nil {
				t.Fatal("uncertain effect accepted")
			}
			starts := s.starts
			if l.Run(context.Background()) == nil || s.starts != starts {
				t.Fatal("repeated uncertain start")
			}
			if l.Close() != nil {
				t.Fatal("no active child but guards not closed")
			}
		})
	}
}

func TestCancellationDoesNotCloseOrKillWorker(t *testing.T) {
	s := fake()
	process := &fakeChild{done: make(chan struct{})}
	s.process = process
	l := ready(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	returned := make(chan error, 1)
	go func() { returned <- l.Run(ctx) }()
	// Observe the lease state under its lock, not unsynchronized fixture counters.
	deadline := time.After(3 * time.Second)
	for {
		l.mu.Lock()
		active := l.active
		l.mu.Unlock()
		if active {
			break
		}
		select {
		case <-deadline:
			t.Fatal("worker not started")
		default:
			time.Sleep(time.Millisecond)
		}
	}
	cancel()
	if err := <-returned; !errors.Is(err, ErrActive) {
		t.Fatal("cancel implied exit", err)
	}
	if l.Close() != ErrActive || process.closed || s.closes != 0 {
		t.Fatal("active child lost guards")
	}
	if l.Run(context.Background()) == nil {
		t.Fatal("cancel authorized replay")
	}
	close(process.done)
	select {
	case <-l.done:
	case <-time.After(3 * time.Second):
		t.Fatal("exit not observed")
	}
	if l.Wait(context.Background()) != nil {
		t.Fatal("read-only consultation after exit failed")
	}
	if l.Close() != nil || !process.closed || s.closes != 1 {
		t.Fatal("known exit did not release")
	}
}

func TestWaitFailureQuarantinesHandles(t *testing.T) {
	s := fake()
	process := exited()
	process.failure = ErrActive
	s.process = process
	l := ready(t, s)
	if l.Run(context.Background()) != ErrActive || l.Close() != ErrActive || process.closed || s.closes != 0 {
		t.Fatal("unknown exit released resources")
	}
	if _, ok := uncertain.Load(l); !ok {
		t.Fatal("uncertain resources not retained")
	}
	// Only synthetic in-memory fixture references, never a native handle/journal.
	uncertain.Delete(l)
}

func TestConcurrentHandoffAtMostOnce(t *testing.T) {
	s := fake()
	s.process = exited()
	l := ready(t, s)
	var group sync.WaitGroup
	results := make(chan error, 32)
	for i := 0; i < 32; i++ {
		group.Go(func() { results <- l.Run(context.Background()) })
	}
	group.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 || s.starts != 1 || l.Close() != nil {
		t.Fatal("concurrent replay", success, s.starts)
	}
}

func TestZeroLeaseAndCancelledHandoff(t *testing.T) {
	var l Lease
	if l.Wait(context.Background()) == nil || l.Run(context.Background()) == nil || l.Close() == nil {
		t.Fatal("zero lease admitted")
	}
	s := fake()
	readyLease := ready(t, s)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if readyLease.Run(ctx) == nil || s.starts != 0 || readyLease.Run(context.Background()) == nil {
		t.Fatal("cancelled handoff replayed")
	}
	if readyLease.Close() != nil {
		t.Fatal("close unused lease")
	}
}

// Even after a successful initial validation, the copy must match the pins.
type changingFS struct {
	fs.FS
	opens map[string]int
}

func (s changingFS) Open(name string) (fs.File, error) {
	file, err := s.FS.Open(name)
	if err != nil || name != setupbundle.Names()[0] {
		return file, err
	}
	s.opens[name]++
	if s.opens[name] > 1 {
		_ = file.Close()
		return &changedFile{Reader: bytes.NewReader([]byte("changed synthetic bytes"))}, nil
	}
	return file, nil
}

type changedFile struct{ *bytes.Reader }

func (*changedFile) Close() error               { return nil }
func (*changedFile) Stat() (fs.FileInfo, error) { return nil, ErrStage }
func TestChangedSourceBetweenVerifyAndCopy(t *testing.T) {
	source, pins := payloadFixture()
	s := fake()
	l, err := prepare(context.Background(), changingFS{source, map[string]int{}}, pins, func(setupbundle.Report) (store, error) { return s, nil })
	if err == nil || l != nil || s.starts != 0 || s.closes != 1 || s.files["stage-intent.json"] == nil {
		t.Fatal("changed input admitted")
	}
}
