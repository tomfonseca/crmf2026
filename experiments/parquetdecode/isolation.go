package parquetdecode

import (
	"os"
	"runtime"
	"strconv"
	"strings"
)

// Refuse normal processes. These checks complement, not replace, the parent
// harness's read-only/no-network/tmpfs/timeout policy. No environment-only claim
// is accepted as a memory/CPU/pid limit. Cgroup v2 scratch profile only.
func isolatedWorker() bool {
	if runtime.GOOS != "linux" || os.Geteuid() != 65532 || os.Getenv("CRMF_PARQUET_DECODE_EXPERIMENT") != "1" {
		return false
	}
	status, e := os.ReadFile("/proc/self/status")
	if e != nil {
		return false
	}
	caps, nnp := false, false
	for _, line := range strings.Split(string(status), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "CapEff:" {
			caps = f[1] == "0000000000000000"
		}
		if len(f) == 2 && f[0] == "NoNewPrivs:" {
			nnp = f[1] == "1"
		}
	}
	if !caps || !nnp || !boundedCgroup("memory.max", 256<<20) || !boundedCgroup("pids.max", 128) {
		return false
	}
	raw, e := os.ReadFile("/sys/fs/cgroup/cpu.max")
	if e != nil {
		return false
	}
	f := strings.Fields(string(raw))
	if len(f) != 2 {
		return false
	}
	quota, e1 := strconv.ParseInt(f[0], 10, 64)
	period, e2 := strconv.ParseInt(f[1], 10, 64)
	return e1 == nil && e2 == nil && quota > 0 && period > 0 && quota <= period
}
func boundedCgroup(name string, maximum int64) bool {
	b, e := os.ReadFile("/sys/fs/cgroup/" + name)
	if e != nil {
		return false
	}
	n, e := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	return e == nil && n > 0 && n <= maximum
}
