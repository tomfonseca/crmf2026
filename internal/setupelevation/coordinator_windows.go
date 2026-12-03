//go:build windows

package setupelevation

import (
	"context"
	"encoding/hex"
	"golang.org/x/sys/windows"
	"runtime"
	"time"
	"unsafe"
)

type coordinatorPipe struct {
	handle windows.Handle
	closed bool
	err    error
}

func (p *coordinatorPipe) close() error {
	if p.closed {
		return p.err
	}
	p.closed = true
	if windows.CloseHandle(p.handle) != nil {
		p.err = ErrElevation
		uncertain.Store(p, p)
	}
	return p.err
}
func coordinatorName(source *Source) string {
	return `\\.\pipe\CRMF-Setup-Journey-v1-` + hex.EncodeToString(source.original.SHA256[:])
}
func nativeCoordinator(ctx context.Context, source *Source) (*Coordinator, bool, error) {
	name := coordinatorName(source)
	h, err := pipeClientName(name)
	if err == nil {
		forwarded, err := forwardOriginal(ctx, h, source, peerFacts)
		if windows.CloseHandle(h) != nil {
			uncertain.Store(h, source)
			return nil, true, ErrElevation
		}
		return nil, forwarded, err
	}
	if err == windows.ERROR_PIPE_BUSY {
		return nil, true, ErrAlreadyRunning
	}
	// Endpoint absence merely allows FIRST_INSTANCE creation. It does NOT prove
	// original writer quiescence or permit replacing a consumed stage/admission.
	if err != windows.ERROR_FILE_NOT_FOUND {
		return nil, false, ErrElevation
	}
	h, err = createCoordinatorPipe(name)
	if err != nil {
		return nil, false, ErrElevation
	}
	return startCoordinator(ctx, h, source, peerFacts), false, nil
}
func createCoordinatorPipe(value string) (windows.Handle, error) {
	sd, err := windows.SecurityDescriptorFromString("O:BAD:P(A;;GA;;;SY)(A;;GA;;;BA)")
	if err != nil {
		return 0, ErrElevation
	}
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	name, _ := windows.UTF16PtrFromString(value)
	h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_TYPE_BYTE|windows.PIPE_NOWAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 4096, 4096, 0, &attr)
	runtime.KeepAlive(sd)
	if err != nil {
		return 0, ErrElevation
	}
	if err = windows.ConnectNamedPipe(h, nil); err != nil && err != windows.ERROR_PIPE_LISTENING && err != windows.ERROR_PIPE_CONNECTED {
		if windows.CloseHandle(h) != nil {
			uncertain.Store(h, h)
		}
		return 0, ErrElevation
	}
	return h, nil
}
func forwardOriginal(ctx context.Context, h windows.Handle, source *Source, verify peerVerifier) (bool, error) {
	var pid uint32
	if windows.GetNamedPipeServerProcessId(h, &pid) != nil || pid == 0 {
		return true, ErrElevation
	}
	f, err := verify(ctx, pid)
	if err != nil || !source.original.matches(f) || source.recheck() != nil {
		return true, ErrElevation
	}
	// Foreground permission only, not execution authority. Failure merely lets
	// Windows flash the taskbar; never inject input or force activation.
	focus := windows.NewLazySystemDLL("user32.dll").NewProc("AllowSetForegroundWindow")
	if focus.Find() == nil {
		_, _, _ = focus.Call(uintptr(pid))
	}
	if writeFrame(h, []byte("CRMFRES1")) != nil {
		return true, ErrElevation
	}
	body, err := readFrameCtx(ctx, h, 8)
	if err != nil {
		return true, err
	}
	switch string(body) {
	case "CRMFYES1":
		return true, nil
	case "CRMFBUS1":
		return true, ErrAlreadyRunning
	default:
		return true, ErrElevation
	}
}
func startCoordinator(ctx context.Context, h windows.Handle, source *Source, verify peerVerifier) *Coordinator {
	run, cancel := context.WithCancel(ctx)
	c := &Coordinator{requests: make(chan struct{}, 1), stop: cancel, done: make(chan struct{}), native: &coordinatorPipe{handle: h}}
	go func() {
		defer close(c.done)
		for run.Err() == nil {
			var pid uint32
			if windows.GetNamedPipeClientProcessId(h, &pid) != nil {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			accepted := false
			f, err := verify(run, pid)
			if err == nil && source.original.matches(f) && source.recheck() == nil {
				body, err := readFrameCtx(run, h, 8)
				if err == nil && string(body) == "CRMFRES1" {
					c.mu.Lock()
					if c.paused && !c.closed {
						c.paused = false
						c.requests <- struct{}{}
						accepted = true
					}
					c.mu.Unlock()
				}
			}
			reply := "CRMFBUS1"
			if accepted {
				reply = "CRMFYES1"
			}
			_ = writeFrame(h, []byte(reply))
			// Wait for client close so buffered ACK is not discarded by Disconnect.
			// A canceled server never kills/cancels an installer process.
			deadline := time.Now().Add(5 * time.Second)
			for run.Err() == nil && time.Now().Before(deadline) {
				var b [1]byte
				var got uint32
				err := windows.ReadFile(h, b[:], &got, nil)
				if err == windows.ERROR_BROKEN_PIPE || err == windows.ERROR_PIPE_NOT_CONNECTED {
					break
				}
				if got != 0 {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			if run.Err() != nil {
				return
			}
			if err := windows.DisconnectNamedPipe(h); err != nil && err != windows.ERROR_PIPE_NOT_CONNECTED {
				c.mu.Lock()
				c.err = ErrElevation
				c.mu.Unlock()
				return
			}
			if err := windows.ConnectNamedPipe(h, nil); err != nil && err != windows.ERROR_PIPE_LISTENING && err != windows.ERROR_PIPE_CONNECTED {
				c.mu.Lock()
				c.err = ErrElevation
				c.mu.Unlock()
				return
			}
		}
	}()
	return c
}
