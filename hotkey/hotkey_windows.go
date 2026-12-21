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
	HOTKEY_ID     = 1
	MOD_NO_REPEAT = 0x4000
	VK_F8         = 0x77
	WM_HOTKEY     = 0x0312
	WM_QUIT       = 0x0012
	WM_NULL       = 0x0000
	PM_NO_REMOVE  = 0x0000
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
		_, _, _ = procPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, WM_NULL, WM_NULL, PM_NO_REMOVE)

		r, _, callErr := procRegisterHotKey.Call(0, HOTKEY_ID, MOD_NO_REPEAT, VK_F8)
		if r == 0 {
			ready <- fmt.Errorf("registering F8 (is another program using it?): %w", callErr)
			return
		}
		defer func() {
			if r, _, callErr := procUnregisterHotKey.Call(0, HOTKEY_ID); r == 0 {
				log.Warnw("unregistering F8 failed", "error", callErr)
			}
		}()

		threadID <- windows.GetCurrentThreadId()
		ready <- nil

		for {
			ret, _, callErr := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
			if int32(ret) < 0 {
				log.Errorw("hotkey message loop failed, F8 is disabled", "error", callErr)
				return
			}
			if ret == 0 {
				return
			}
			if m.message == WM_HOTKEY {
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
		if r, _, callErr := procPostThreadMsg.Call(uintptr(tid), WM_QUIT, 0, 0); r == 0 {
			log.Warnw("stopping hotkey thread failed", "error", callErr)
		}
	}()
	log.Infow("scout snap: press F8")
	return ch, nil
}
