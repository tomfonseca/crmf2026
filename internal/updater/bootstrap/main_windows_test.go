//go:build windows

package bootstrap

import (
	"github.com/crmf/crmf/internal/agent/testenv"
	"os"
	"testing"
)

func TestMain(m *testing.M) { os.Exit(testenv.Run(m.Run)) }
