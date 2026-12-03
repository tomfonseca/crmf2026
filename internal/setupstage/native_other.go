//go:build !windows

package setupstage

import "github.com/crmf/crmf/internal/setupbundle"

func nativeFactory(setupbundle.Report) (store, error)                 { return nil, ErrStage }
func nativeRecoverPrepared(setupbundle.Report) (recoveryStore, error) { return nil, ErrStage }
