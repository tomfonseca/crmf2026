//go:build windows

package deltasync

import (
	"github.com/crmf/crmf/internal/agent/testenv"
	"os"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(testenv.Run(m.Run)) }
