//go:build !windows

package main

import "github.com/google/uuid"

func serveWindows(_ string) int                   { return 2 }
func serveWindowsTrial(_ string, _ uuid.UUID) int { return 2 }
