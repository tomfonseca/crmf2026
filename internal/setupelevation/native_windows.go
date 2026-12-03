//go:build windows

package setupelevation

import (
	"context"
	"encoding/binary"
	"github.com/crmf/crmf/internal/setuppublisher"
	"golang.org/x/sys/windows"
	"time"
	"unsafe"
)

const grant = "CRMFUG01"
const ready = "CRMFUR01"
const jobQuery = uint32(4)

type nativeCustody struct {
	pipe, process, job    windows.Handle
	local, proven, closed bool
	closeErr              error
}

func (n *nativeCustody) close() error {
	if n.closed {
		return n.closeErr
	}
	if !n.local && !n.proven {
		return ErrElevation
	}
	n.closed = true
	for _, h := range []windows.Handle{n.pipe, n.job, n.process} {
		if h != 0 && windows.CloseHandle(h) != nil {
			n.closeErr = ErrElevation
			uncertain.Store(n, n)
			return n.closeErr
		}
	}
	return nil
}
func nativeEnter(ctx context.Context, a *Admission, s session) error {
	n := &nativeCustody{proven: true}
	a.native = n
	if Requirements() != nil {
		return ErrRequirements
	}
	if s.pid != 0 {
		if !windows.GetCurrentProcessToken().IsElevated() || s.pid == windows.GetCurrentProcessId() {
			return ErrElevation
		}
		if err := childHandshake(ctx, a, n, s); err != nil {
			return err
		}
		a.RunHere = true
		return nil
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		// Direct administrative invocation needs no UAC, but keeps exact source and
		// an enclosing zero-policy native group before ANY operational dispatch.
		if err := joinCurrent(n); err != nil {
			return err
		}
		a.RunHere = true
		return nil
	}
	return elevateParent(ctx, a, n)
}
func pipeServer(s session) (windows.Handle, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return 0, ErrElevation
	}
	sid := user.User.Sid.String()
	sd, err := windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;" + sid + ")")
	if err != nil {
		return 0, ErrElevation
	}
	attr := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: sd}
	name, _ := windows.UTF16PtrFromString(s.pipeName())
	h, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_TYPE_BYTE|windows.PIPE_NOWAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 4096, 4096, 0, &attr)
	if err != nil {
		return 0, ErrElevation
	}
	err = windows.ConnectNamedPipe(h, nil)
	if err != nil && err != windows.ERROR_PIPE_LISTENING && err != windows.ERROR_PIPE_CONNECTED {
		if windows.CloseHandle(h) != nil {
			uncertain.Store(h, h)
		}
		return 0, ErrElevation
	}
	return h, nil
}
func pipeClient(s session) (windows.Handle, error) { return pipeClientName(s.pipeName()) }
func pipeClientName(value string) (windows.Handle, error) {
	name, _ := windows.UTF16PtrFromString(value)
	h, err := windows.CreateFile(name, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
	if err != nil {
		return 0, err // preserve local endpoint absence/busy internally, never writer quiescence
	}
	mode := uint32(windows.PIPE_NOWAIT)
	if windows.SetNamedPipeHandleState(h, &mode, nil, nil) != nil {
		if windows.CloseHandle(h) != nil {
			uncertain.Store(h, h)
		}
		return 0, ErrElevation
	}
	return h, nil
}
func readFrame(h windows.Handle, size int) ([]byte, error) {
	return readFrameCtx(context.Background(), h, size)
}
func readFrameCtx(ctx context.Context, h windows.Handle, size int) ([]byte, error) {
	if size < 1 || size > 128 {
		return nil, ErrElevation
	}
	data := make([]byte, size)
	offset := 0
	deadline := time.Now().Add(120 * time.Second)
	for offset < size {
		if ctx.Err() != nil {
			return nil, ErrElevation
		}
		var count uint32
		err := windows.ReadFile(h, data[offset:], &count, nil)
		if count > uint32(size-offset) {
			return nil, ErrElevation
		}
		offset += int(count)
		if err != nil && err != windows.ERROR_NO_DATA && err != windows.ERROR_PIPE_LISTENING {
			return nil, ErrElevation
		}
		if time.Now().After(deadline) {
			return nil, ErrElevation
		}
		if offset < size {
			time.Sleep(10 * time.Millisecond)
		}
	}
	return data, nil
}
func writeFrame(h windows.Handle, data []byte) error {
	if len(data) < 1 || len(data) > 128 {
		return ErrElevation
	}
	var written uint32
	if windows.WriteFile(h, data, &written, nil) != nil || written != uint32(len(data)) {
		return ErrElevation
	}
	return nil
}
func connectOriginal(h, process windows.Handle, pid uint32) error {
	deadline := time.Now().Add(120 * time.Second)
	for time.Now().Before(deadline) {
		var actual uint32
		if windows.GetNamedPipeClientProcessId(h, &actual) == nil {
			if actual != pid {
				return ErrElevation
			}
			return nil
		}
		status, err := windows.WaitForSingleObject(process, 0)
		if err != nil || status != uint32(windows.WAIT_TIMEOUT) {
			return ErrElevation
		}
		time.Sleep(10 * time.Millisecond)
	}
	return ErrElevation
}
func peerFacts(ctx context.Context, pid uint32) (facts, error) {
	var none facts
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return none, ErrElevation
	}
	var path [512]uint16
	size := uint32(len(path))
	queryErr := windows.QueryFullProcessImageName(h, 0, &path[0], &size)
	closeErr := windows.CloseHandle(h)
	if queryErr != nil || closeErr != nil || size == 0 || size >= uint32(len(path)) {
		if closeErr != nil {
			uncertain.Store(h, h)
		}
		return none, ErrElevation
	}
	name := windows.UTF16ToString(path[:size])
	publisher, err := setuppublisher.AdmitWorker(ctx, name)
	if err != nil {
		return none, ErrElevation
	}
	file, err := openSource(name)
	if err != nil {
		if publisher.Close() != nil {
			uncertain.Store(publisher, publisher)
		}
		return none, ErrElevation
	}
	f, err := file.facts()
	if file.close() != nil {
		uncertain.Store(file, file)
		uncertain.Store(publisher, publisher)
		return none, ErrElevation
	}
	if publisher.Close() != nil {
		uncertain.Store(publisher, publisher)
		return none, ErrElevation
	}
	if err != nil {
		return none, ErrElevation
	}
	return f, nil
}

type peerVerifier func(context.Context, uint32) (facts, error)

func childHandshake(ctx context.Context, a *Admission, n *nativeCustody, s session) error {
	return childProtocol(ctx, a, n, s, peerFacts)
}
func childProtocol(ctx context.Context, a *Admission, n *nativeCustody, s session, verify peerVerifier) error {
	h, err := pipeClient(s)
	if err != nil {
		return err
	}
	n.pipe = h
	var server uint32
	if windows.GetNamedPipeServerProcessId(h, &server) != nil || server != s.pid {
		return ErrElevation
	}
	peer, err := verify(ctx, server)
	if err != nil || !a.source.original.matches(peer) || a.source.recheck() != nil {
		return ErrElevation
	}
	if writeFrame(h, a.source.original.encode()) != nil {
		return ErrElevation
	}
	body, err := readFrame(h, 8)
	if err != nil || string(body) != grant {
		return ErrElevation
	}
	if joinCurrent(n) != nil {
		return ErrElevation
	}
	parent, err := windows.OpenProcess(windows.PROCESS_DUP_HANDLE, false, server)
	if err != nil {
		return ErrElevation
	}
	var remote windows.Handle
	duplicateErr := windows.DuplicateHandle(windows.CurrentProcess(), n.job, parent, &remote, jobQuery|windows.READ_CONTROL, false, 0)
	closeErr := windows.CloseHandle(parent)
	if closeErr != nil {
		uncertain.Store(parent, parent)
	}
	if duplicateErr != nil || closeErr != nil {
		return ErrElevation
	}
	// Read-only job handle belongs to the original parent, not this process. It
	// cannot assign/terminate/set limits. Never use CLOSE_SOURCE on uncertainty.
	frame := make([]byte, 16)
	copy(frame, "CRMFUJ01")
	binary.BigEndian.PutUint64(frame[8:], uint64(remote))
	if writeFrame(h, frame) != nil {
		return ErrElevation
	}
	body, err = readFrame(h, 8)
	if err != nil || string(body) != ready || a.source.recheck() != nil {
		return ErrElevation
	}
	return nil // all installation filesystem/SCM/database effects remain after this
}
func elevateParent(ctx context.Context, a *Admission, n *nativeCustody) error {
	s, err := newSession(windows.GetCurrentProcessId())
	if err != nil {
		return err
	}
	n.pipe, err = pipeServer(s)
	if err != nil {
		return err
	}
	if a.source.recheck() != nil {
		return ErrElevation
	}
	n.proven = false
	process, launched, launchErr := shellElevation(a.source.path, s.argument())
	n.process = process
	if !launched && process == 0 {
		n.proven = true
		return ErrElevation
	}
	if process == 0 {
		a.Hold = true
		return ErrElevation
	}
	pid, err := windows.GetProcessId(process)
	if err != nil || pid == 0 {
		a.Hold = true
		return ErrElevation
	}
	handshakeErr := launchErr
	if handshakeErr == nil {
		handshakeErr = parentHandshake(ctx, a, n, pid)
	}
	// If no grant/ACK succeeded the admitted child still exits before installation.
	// Close pipe to release a waiting child. Never kill/relaunch or discard handle.
	if handshakeErr != nil && n.pipe != 0 {
		if windows.CloseHandle(n.pipe) != nil {
			a.Hold = true
			return ErrElevation
		}
		n.pipe = 0
	}
	timeout := uint32(windows.INFINITE)
	if handshakeErr != nil {
		timeout = 150000
	}
	status, err := windows.WaitForSingleObject(process, timeout)
	if err != nil || status != windows.WAIT_OBJECT_0 {
		a.Hold = true
		return ErrElevation
	}
	if n.job != 0 && waitScopeEmpty(n.job) != nil {
		a.Hold = true
		return ErrElevation
	}
	n.proven = true
	if windows.GetExitCodeProcess(process, &a.ExitCode) != nil {
		a.Hold = true
		return ErrElevation
	}
	if handshakeErr != nil || a.ExitCode != 0 {
		return ErrElevation
	}
	return nil
}
func parentHandshake(ctx context.Context, a *Admission, n *nativeCustody, pid uint32) error {
	return parentProtocol(ctx, a, n, pid, peerFacts)
}
func parentProtocol(ctx context.Context, a *Admission, n *nativeCustody, pid uint32, verify peerVerifier) error {
	if connectOriginal(n.pipe, n.process, pid) != nil {
		return ErrElevation
	}
	data, err := readFrame(n.pipe, 52)
	if err != nil {
		return err
	}
	f, err := decodeFacts(data)
	if err != nil || !a.source.original.matches(f) {
		return ErrElevation
	}
	// PID is from the original ShellExecuteEx native handle AND pipe kernel peer.
	// Original signed source/file identity independently rechecked on BOTH sides.
	peer, err := verify(ctx, pid)
	if err != nil || !a.source.original.matches(peer) || a.source.recheck() != nil {
		return ErrElevation
	}
	if writeFrame(n.pipe, []byte(grant)) != nil {
		return ErrElevation
	}
	frame, err := readFrame(n.pipe, 16)
	if err != nil || string(frame[:8]) != "CRMFUJ01" {
		return ErrElevation
	}
	value := binary.BigEndian.Uint64(frame[8:])
	if value == 0 || uint64(uintptr(value)) != value {
		return ErrElevation
	}
	n.job = windows.Handle(value)
	if scopeContainsOnly(n.job, pid) != nil {
		return ErrElevation
	}
	// Mark possible dispatch BEFORE one write; lost/partial ACK is not permission
	// to launch again. We already retain the original process and QUERY-only job.
	return writeFrame(n.pipe, []byte(ready))
}
