//go:build windows && (amd64 || arm64)

package video

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"runtime"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/ui"
)

// TestMFBackToBackSeekPosition checks that Position does not report 0 while
// Media Foundation is still completing the second of two back-to-back seeks
// after the first seek's eventSeeked cleared seekSince (#4027).
func TestMFBackToBackSeekPosition(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "seconds.mkv", time.Time{}, bytes.NewReader(secondsMKV))
	}))
	t.Cleanup(srv.Close)
	p, tt, shows := played(t, func() (*ui.VideoPlayer, error) { return OpenURL(srv.URL + "/seconds.mkv") })
	p.Pause()
	const first, second = 500 * time.Millisecond, 1500 * time.Millisecond
	p.Seek(first)
	p.Seek(second)
	wait.Until(t, "the picture at 1.5s", func() bool {
		tt.Frame()
		checkErr(t, p)
		if pos := p.Position(); pos < first-100*time.Millisecond {
			t.Fatalf("during back-to-back seek to %v: position dropped to %v", second, pos)
		}
		return near(shows(), green)
	})
	if pos := p.Position(); pos < second-100*time.Millisecond || pos > second+100*time.Millisecond {
		t.Errorf("sought to %v: position %v", second, pos)
	}
}

// mfFrameStub supplies only the COM methods Frame uses. It lets the test
// omit PLAYING/CANPLAY entirely, and control whether a new picture really
// reaches the shared texture, without a decoder or a display driver.
type mfFrameStub struct {
	vtbl                    *[45]uintptr
	tick, acquire, transfer uintptr
	w, h                    uint32
}

// Callbacks are made once: Windows cannot free a syscall callback.
var mfFrameVtbl = func() [45]uintptr {
	var v [45]uintptr
	v[engineOnVideoStreamTick] = syscall.NewCallback(func(obj, pts uintptr) uintptr {
		*(*int64)(cptr(pts)) = 0
		return (*mfFrameStub)(cptr(obj)).tick
	})
	v[engineGetNativeVideoSize] = syscall.NewCallback(func(obj, w, h uintptr) uintptr {
		s := (*mfFrameStub)(cptr(obj))
		*(*uint32)(cptr(w)), *(*uint32)(cptr(h)) = s.w, s.h
		return 0
	})
	v[engineTransferVideoFrame] = syscall.NewCallback(func(obj, tex, src, dst, border uintptr) uintptr {
		return (*mfFrameStub)(cptr(obj)).transfer
	})
	v[keyedAcquireSync] = syscall.NewCallback(func(obj, key, timeout uintptr) uintptr {
		return (*mfFrameStub)(cptr(obj)).acquire
	})
	v[keyedReleaseSync] = syscall.NewCallback(func(obj, key uintptr) uintptr { return 0 })
	v[engineIsSeeking] = syscall.NewCallback(func(obj uintptr) uintptr { return 0 })
	return v
}()

func stubMFFrame() (*mfEngine, *mfFrameStub) {
	s := &mfFrameStub{vtbl: &mfFrameVtbl, w: 4, h: 4}
	obj := uintptr(unsafe.Pointer(s))
	e := &mfEngine{engine: obj, shown: 0, state: ui.VideoReady}
	for i := range e.ring {
		e.ring[i] = sharedFrame{tex: 1, mutex: obj, w: 4, h: 4, surface: &scene.Surface{}}
	}
	return e, s
}

func TestMFSeekBufferingRecoversByFrame(t *testing.T) {
	e, s := stubMFFrame()
	defer runtime.KeepAlive(s)
	e.event(eventWaiting, 0, 0)
	e.seekSince = time.Now()
	e.event(eventSeeked, 0, 0)
	if state, _ := e.State(); state != ui.VideoBuffering {
		t.Fatal("SEEKED alone cleared buffering")
	}
	for _, step := range []struct {
		name                    string
		tick, acquire, transfer uintptr
		width                   uint32
		want                    ui.VideoState
		changed                 bool
	}{
		{"cached picture", 1, 0, 0, 4, ui.VideoBuffering, false}, // S_FALSE
		{"no video size", 0, 0, 0, 0, ui.VideoBuffering, false},
		{"texture busy", 0, 0x102, 0, 4, ui.VideoBuffering, false}, // WAIT_TIMEOUT
		{"transfer failed", 0, 0, 0x80004005, 4, ui.VideoBuffering, false},
		{"new picture", 0, 0, 0, 4, ui.VideoReady, true},
	} {
		t.Run(step.name, func(t *testing.T) {
			s.tick, s.acquire, s.transfer, s.w = step.tick, step.acquire, step.transfer, step.width
			_, changed, ok := e.Frame(time.Time{})
			state, err := e.State()
			if !ok || changed != step.changed || state != step.want || err != nil {
				t.Fatalf("picture %v, changed %v, state %v, err %v; want changed %v, state %v", ok, changed, state, err, step.changed, step.want)
			}
		})
	}
	// Recovery must not suppress a later, genuine stall.
	e.event(eventWaiting, 0, 0)
	s.tick = 1
	e.Frame(time.Time{})
	if state, _ := e.State(); state != ui.VideoBuffering {
		t.Fatal("cached recovered picture hid a new stall")
	}
}

func TestMFFramePreservesTerminalState(t *testing.T) {
	for _, state := range []ui.VideoState{ui.VideoLoading, ui.VideoReady, ui.VideoEnded, ui.VideoFailed} {
		e, s := stubMFFrame()
		e.state = state
		if state == ui.VideoFailed {
			e.err = errors.New("decoder failed")
		}
		wantErr := e.err
		_, changed, ok := e.Frame(time.Time{})
		got, err := e.State()
		want := state
		if state == ui.VideoLoading {
			want = ui.VideoReady
		}
		if !ok || !changed || got != want || err != wantErr {
			t.Fatalf("from %v: picture %v, changed %v, state %v, err %v", state, ok, changed, got, err)
		}
		runtime.KeepAlive(s)
	}
}
