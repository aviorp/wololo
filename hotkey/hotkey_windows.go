//go:build windows

package hotkey

import (
	"context"
	"fmt"
	"runtime"
	"unsafe"

	"go.uber.org/zap"
	"golang.org/x/sys/windows"
)

const (
	hotkeyID    = 1
	modNoRepeat = 0x4000
	vkF8        = 0x77
	wmHotkey    = 0x0312
	wmQuit      = 0x0012
	wmNull      = 0x0000
	pmNoRemove  = 0x0000
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procGetMessage       = user32.NewProc("GetMessageW")
	procPeekMessage      = user32.NewProc("PeekMessageW")
	procPostThreadMsg    = user32.NewProc("PostThreadMessageW")
)

type point struct{ x, y int32 }

type msg struct {
	hwnd    windows.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

// Listen registers F8 as a global hotkey on a dedicated OS thread. The thread is stopped
// and the hotkey released when ctx is cancelled.
func Listen(ctx context.Context, log *zap.SugaredLogger) (<-chan struct{}, error) {
	ch := make(chan struct{}, 1)
	ready := make(chan error, 1)
	threadID := make(chan uint32, 1)

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		var m msg
		// Force creation of this thread's message queue before anything posts to it.
		procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, wmNull, wmNull, pmNoRemove)

		r, _, callErr := procRegisterHotKey.Call(0, hotkeyID, modNoRepeat, vkF8)
		if r == 0 {
			ready <- fmt.Errorf("registering F8 (is another program using it?): %w", callErr)
			return
		}
		defer procUnregisterHotKey.Call(0, hotkeyID)

		threadID <- windows.GetCurrentThreadId()
		ready <- nil

		for {
			ret, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) <= 0 {
				return
			}
			if m.message == wmHotkey {
				select {
				case ch <- struct{}{}:
				default:
				}
			}
		}
	}()

	if err := <-ready; err != nil {
		return nil, err
	}
	tid := <-threadID
	go func() {
		<-ctx.Done()
		procPostThreadMsg.Call(uintptr(tid), wmQuit, 0, 0)
	}()
	log.Infow("scout snap: press F8")
	return ch, nil
}
