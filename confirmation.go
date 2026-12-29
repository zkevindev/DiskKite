package main

import (
	"context"
	"github.com/egoist/mygo"
)

type nativeCallerKey struct{}

// IPC keeps its original caller. Only a native event handler can supply the
// private window context. Neither CLI nor path strings grant permission.
func confirmationWindow(ctx context.Context) *mygo.Window {
	if w := mygo.CallerWindow(ctx); w != nil {
		return w
	}
	w, _ := ctx.Value(nativeCallerKey{}).(*mygo.Window)
	if w == nil || w.IsDestroyed() {
		return nil
	}
	return w
}
