//go:build !windows

package hotkey

import (
	"bufio"
	"context"
	"os"

	"go.uber.org/zap"
)

// Listen treats Enter on stdin as a scout snap. The reader goroutine ends with the process,
// since a blocked stdin read cannot be cancelled.
func Listen(ctx context.Context, log *zap.SugaredLogger) (<-chan struct{}, error) {
	ch := make(chan struct{}, 1)
	go func() {
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			if ctx.Err() != nil {
				return
			}
			select {
			case ch <- struct{}{}:
			default:
			}
		}
	}()
	log.Infow("scout snap: press Enter")
	return ch, nil
}
