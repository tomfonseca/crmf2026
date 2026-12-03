//go:build !windows

package bootstrap

import (
	"context"
	"github.com/crmf/crmf/internal/installer/serviceproof"
)

type nativeServiceExecutor struct{}

func (nativeServiceExecutor) Register(context.Context, serviceproof.Plan) error { return ErrState }
func (nativeServiceExecutor) Start(context.Context, serviceproof.Plan) error    { return ErrState }
