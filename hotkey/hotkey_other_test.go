//go:build !windows

package hotkey

import (
	"context"
	"testing"

	"go.uber.org/zap"
)

func TestListenOtherReturnsChannel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := Listen(ctx, zap.NewNop().Sugar())
	if err != nil || ch == nil {
		t.Fatalf("ch=%v err=%v", ch, err)
	}
}
