package video

import (
	"bytes"
	"errors"
	"image/color"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/egoist/mygo/internal/scene"
	"github.com/egoist/mygo/internal/wait"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestFailedStays checks that a video AVFoundation gives no picture for
// stays failed, its player paused, as the watching goroutine polls it
// on, and as the app plays it again or changes its rate: the poll after
// the one that failed it made it ready again, with its error, and a
// looping one that played to its end without a picture played again.
// It opens each from a file, which AVFoundation reads as its container.
func TestFailedStays(t *testing.T) {
	for _, v := range []struct {
		name string
		data []byte
	}{{"vp9.mp4", vp9MP4}, {"h264.avi", h264AVI}} {
		t.Run(v.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), v.name)
			if err := os.WriteFile(path, v.data, 0o644); err != nil {
				t.Fatal(err)
			}
			eng, err := newEngine(source{url: fileURL(path), path: path})
			if err != nil {
				t.Fatal(err)
			}
			e := eng.(*avEngine)
			t.Cleanup(func() { e.Close() })
			e.SetMuted(true)
			e.SetLoop(true)
			e.Play()
			wait.Until(t, "a picture or an error", func() bool {
				_, _, ok := e.Frame(time.Now())
				st, _ := e.State()
				return ok || st == ui.VideoFailed
			})
			if st, _ := e.State(); st != ui.VideoFailed {
				t.Skip("the system plays it")
			}
			check := func(after string) {
				t.Helper()
				defer pooled()()
				e.mu.Lock()
				e.poll()
				e.mu.Unlock()
				if st, err := e.State(); st != ui.VideoFailed || err == nil {
					t.Errorf("after %s: state %v, err %v; want failed", after, st, err)
				}
				if r := msgFloat32(e.player, sel("rate")); r != 0 {
					t.Errorf("after %s: the player plays at %v", after, r)
				}
			}
			check("another poll")
			e.Play()
			check("Play")
			e.SetRate(2)
			check("SetRate")
		})
	}
}

// TestEndBeforeSeekPassedOver checks that an end of a playthrough before
// a seek, which AVFoundation says after the seek started, as it is not
// done or once it is, does not end the video as it plays on from where it
// was sought: on a busy machine a video that played to its end, sought to
// its start and played again stopped at once.
func TestEndBeforeSeekPassedOver(t *testing.T) {
	t.Run("as the seek is not done", func(t *testing.T) {
		e := openedPaused(t)
		// On the main queue, where AVFoundation completes the seek, which
		// is not done before the block returns.
		onMainQueue(t, func() {
			defer pooled()()
			e.Seek(0)
			sayEnd(e)
			e.Play()
			e.mu.Lock()
			e.poll()
			e.mu.Unlock()
		})
		if st, _ := e.State(); st == ui.VideoEnded {
			t.Fatal("an end said as it sought ended it as it played again")
		}
	})
	t.Run("once the seek is done", func(t *testing.T) {
		e := openedPaused(t)
		e.Seek(600 * time.Millisecond)
		wait.Until(t, "the picture sought, green", func() bool {
			e.Frame(time.Now())
			return near(centre(e), green)
		})
		defer pooled()()
		sayEnd(e)
		e.Play()
		e.mu.Lock()
		e.poll()
		e.mu.Unlock()
		if st, _ := e.State(); st == ui.VideoEnded {
			t.Fatalf("an end said once it sought ended it as it played again, at %v", e.Position())
		}
	})
	// AVFoundation may say only that end, of a playthrough as the seek
	// was not done, and none as the video plays on from where it was
	// sought, past its end: the video ends there all the same. The engine
	// hears no more ends from AVFoundation, for the test to say which.
	t.Run("said once, as the seek is not done", func(t *testing.T) {
		e := openedPaused(t)
		onMainQueue(t, func() {
			defer pooled()()
			e.Seek(0)
			sayEnd(e)
			stopHearingEnds(e)
			e.Play()
		})
		wait.Until(t, "the end", func() bool { st, _ := e.State(); return st == ui.VideoEnded })
	})
	t.Run("said once, once the seek is done", func(t *testing.T) {
		e := openedPaused(t)
		e.Seek(600 * time.Millisecond)
		wait.Until(t, "the picture sought, green", func() bool {
			e.Frame(time.Now())
			return near(centre(e), green)
		})
		onMainQueue(t, func() {
			defer pooled()()
			sayEnd(e)
			stopHearingEnds(e)
			e.Play()
		})
		wait.Until(t, "the end", func() bool { st, _ := e.State(); return st == ui.VideoEnded })
	})
}

// stopHearingEnds stops the engine hearing that its item played to its
// end, as Close does.
func stopHearingEnds(e *avEngine) {
	send(send(class("NSNotificationCenter"), "defaultCenter"), "removeObserver:name:object:",
		endObserver, objc.ID(avPlayedToEnd), e.item)
}

// openedPaused opens rgb.mp4 in an engine, which stands paused at its
// first picture once the watching goroutine read its video track.
func openedPaused(t *testing.T) *avEngine {
	t.Helper()
	eng, err := newEngine(source{data: rgbMP4})
	if err != nil {
		t.Fatal(err)
	}
	e := eng.(*avEngine)
	t.Cleanup(func() { e.Close() })
	e.SetMuted(true)
	wait.Until(t, "the first picture", func() bool {
		_, _, ok := e.Frame(time.Now())
		return ok && e.interval.Load() != 0
	})
	return e
}

// sayEnd says the engine's item played to its end, as AVFoundation does.
func sayEnd(e *avEngine) {
	send(send(class("NSNotificationCenter"), "defaultCenter"), "postNotificationName:object:",
		objc.ID(avPlayedToEnd), e.item)
}

// TestPictureStaysWhileSeeking checks that the picture showing stays until
// a seek is done, and that the first after it is the one sought. The
// output's pictures as a seek is not done may be of the time before it,
// and nothing tells those from the one sought: on a busy machine a video
// sought to its start and played went on from where it stood, then
// jumped back as the seek was done, and a paused one showed a picture
// from before the seek in place of the one sought.
func TestPictureStaysWhileSeeking(t *testing.T) {
	e := openedPaused(t)
	onMainQueue(t, func() {
		e.Seek(900 * time.Millisecond)
		e.Play()
		wait.Until(t, "a picture as the seek is not done", func() bool {
			defer pooled()()
			return e.outputHasPicture()
		})
		if _, changed, _ := e.Frame(time.Now()); changed {
			t.Errorf("showed a picture, %v, as the seek was not done", centre(e))
		}
	})
	wait.Until(t, "a picture once the seek is done", func() bool {
		_, changed, _ := e.Frame(time.Now())
		return changed
	})
	if c := centre(e); !near(c, blue) {
		t.Errorf("the first picture once the seek was done is %v, not the one sought, blue", c)
	}
}

// centre is the colour at the centre of the picture the engine's Frame
// last returned.
func centre(e *avEngine) color.RGBA {
	if e.buf == 0 {
		return color.RGBA{}
	}
	s := &scene.Surface{Format: scene.SurfaceNV12, Matrix: matrixOf(e.buf), Native: e.buf}
	w, h := e.w, e.h
	b := pixelBufferPixels(s, nil, w, h)
	if len(b) < w*h*4 {
		return color.RGBA{}
	}
	i := (h/2*w + w/2) * 4
	return color.RGBA{b[i], b[i+1], b[i+2], b[i+3]}
}

// onMainQueue runs fn on the main queue and waits for it.
func onMainQueue(t *testing.T, fn func()) {
	t.Helper()
	sys, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		t.Fatal(err)
	}
	mainQueue, err := purego.Dlsym(sys, "_dispatch_main_q")
	if err != nil {
		t.Fatal(err)
	}
	var dispatchSync func(queue uintptr, block objc.Block)
	purego.RegisterLibFunc(&dispatchSync, sys, "dispatch_sync")
	block := objc.NewBlock(func(objc.Block) { fn() })
	defer block.Release()
	dispatchSync(mainQueue, block)
}

// TestTimelineFor pins the timeline squeeze: up to maxFullRate the player
// itself makes the speed, above it the timeline alone does, so that the
// player still runs where it hands the video output every picture.
func TestTimelineFor(t *testing.T) {
	for _, c := range []struct {
		speed, factor, rate float64
	}{
		{0.5, 1, 0.5},
		{1, 1, 1},
		{1.5, 1, 1.5},
		{2, 1, 2},
		{2.5, 0.4, 1},
		{3, 1.0 / 3.0, 1},
		{4, 0.25, 1},
	} {
		factor, rate := timelineFor(c.speed)
		if math.Abs(factor-c.factor) > 1e-9 || rate != c.rate {
			t.Errorf("timelineFor(%v) = %v, %v; want %v, %v", c.speed, factor, rate, c.factor, c.rate)
		}
		if got := rate / factor; math.Abs(got-c.speed) > 1e-9 {
			t.Errorf("speed %v: timeline %v at rate %v plays %v×, want %v×", c.speed, factor, rate, got, c.speed)
		}
	}
}

// TestFastStartWaitsForMetadata holds the HTTP source while the engine polls
// more often than the old retry budget allowed. Loading is not evidence that
// a finite video cannot be retimed. Starting at an audio handoff's position,
// duplicate speed delivery, pause/resume and a speed change while loading
// must all preserve the user's latest intent.
func TestFastStartWaitsForMetadata(t *testing.T) {
	for _, action := range []string{"play", "pause", "cancel fast rate"} {
		t.Run(action, func(t *testing.T) {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			gate, requested := make(chan struct{}), make(chan struct{})
			var releaseOnce, requestOnce sync.Once
			release := func() { releaseOnce.Do(func() { close(gate) }) }
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestOnce.Do(func() { close(requested) })
				select {
				case <-gate:
				case <-r.Context().Done():
					return
				}
				w.Header().Set("Content-Type", "video/mp4")
				http.ServeContent(w, r, "rgb.mp4", time.Time{}, bytes.NewReader(rgbMP4))
			}))
			var p *ui.VideoPlayer
			t.Cleanup(func() {
				release()
				if p != nil {
					p.Close()
				}
				server.Close()
			})
			engine, err := newEngine(source{url: server.URL + "/rgb.mp4"})
			if errors.Is(err, ErrUnsupported) {
				t.Skip(err)
			}
			if err != nil {
				t.Fatal(err)
			}
			defer pooled()()
			e := engine.(*avEngine)
			p = ui.NewEngineVideoPlayer(e).SetMuted(true).SetLoop(true)
			p.SetRate(3)
			tt := ui.NewTester(func() {
				img := ui.Video(p)
				img.Style(style.Width(64), style.Height(48))
			}, 64, 48)
			// Window creation and the shared settings deliver this twice.
			p.SetRate(3)
			p.Seek(900 * time.Millisecond)
			wait.For(t, "the blocked HTTP request", requested)
			e.mu.Lock()
			for range 100 {
				e.poll()
			}
			pending, noRetime, state := e.pending, e.noRetime, e.state
			e.mu.Unlock()
			if pending != 1.0/3 || noRetime || state != ui.VideoLoading {
				t.Fatalf("still loading: pending %v, disabled %v, state %v", pending, noRetime, state)
			}
			if action == "pause" {
				p.Pause()
			}
			wantRate := 3.0
			if action == "cancel fast rate" {
				p.SetRate(1.5)
				wantRate = 1.5
			}
			release()
			wait.Until(t, "the first picture after loading", func() bool {
				tt.Frame()
				checkErr(t, p)
				e.mu.Lock()
				retimed := e.pending == 0
				e.mu.Unlock()
				return p.Ready() && retimed
			})
			e.mu.Lock()
			pending, factor, rate := e.pending, e.factor, e.rate
			e.mu.Unlock()
			if pending != 0 || math.Abs(float64(rate)/factor-wantRate) > 1e-6 {
				t.Fatalf("loaded at the wrong speed: pending %v, factor %v, rate %v", pending, factor, rate)
			}
			if action == "pause" {
				if p.Playing() || msgFloat32(e.player, sel("rate")) != 0 {
					t.Fatal("loading completion resumed a paused video")
				}
				if pos := p.Position(); pos < 400*time.Millisecond || pos > 1200*time.Millisecond {
					t.Fatalf("lost the audio handoff's seek: %v", pos)
				}
			} else {
				wait.Until(t, "automatic playback at the requested speed", func() bool {
					tt.Frame()
					checkErr(t, p)
					return math.Abs(float64(msgFloat32(e.player, sel("rate")))/factor-wantRate) < 1e-6
				})
			}
			p.Pause()
			p.Play()
			wait.Until(t, "playback at the requested speed after pause/resume", func() bool {
				tt.Frame()
				checkErr(t, p)
				return math.Abs(float64(msgFloat32(e.player, sel("rate")))/factor-wantRate) < 1e-6
			})
			before := tt.Image().RGBAAt(32, 24)
			wait.Until(t, "a new picture while playing", func() bool {
				tt.Frame()
				checkErr(t, p)
				return tt.Image().RGBAAt(32, 24) != before
			})
		})
	}
}

// TestSeekSlackScalesWithTimeline pins that a seek lands within the same slack
// on the viewer's clock whatever the speed: the tolerance is applied in the
// item's timeline, which runs 1/factor times as long. Without the scaling a
// squeezed timeline allows 1/factor times as much — 1.5 s at 3× — which is a
// visible jump on every drag.
func TestSeekSlackScalesWithTimeline(t *testing.T) {
	for _, c := range []struct {
		speed, factor float64
	}{
		{1, 1}, {1.5, 1}, {2, 1}, {2.5, 0.4}, {3, 1.0 / 3.0}, {4, 0.25},
	} {
		factor, _ := timelineFor(c.speed)
		if factor != c.factor {
			t.Fatalf("timelineFor(%v) = %v; want %v", c.speed, factor, c.factor)
		}
		// On the viewer's clock the slack is what was asked for.
		// time.Duration rounds to whole nanoseconds on the squeezed
		// clock: on the asset clock the error is less than 1/factor ns.
		if got := float64(seekSlack(factor)) / factor; math.Abs(got-float64(seekTolerance)) >= 1/factor {
			t.Errorf("speed %v: slack on the asset clock is %v; want %v", c.speed, got, seekTolerance)
		}
	}
	if got := seekSlack(0); got != seekTolerance {
		t.Errorf("seekSlack(0) = %v; want %v", got, seekTolerance)
	}
}

// TestRetimedItemEnds: the end notification belongs to the replacement
// AVPlayerItem at 3x.
func TestRetimedItemEnds(t *testing.T) {
	p, tt, _ := played(t, func() (*ui.VideoPlayer, error) {
		p, err := OpenData(rgbMP4)
		if err == nil {
			p.SetRate(3)
		}
		return p, err
	})
	wait.Until(t, "end of the compressed timeline", func() bool {
		tt.Frame()
		checkErr(t, p)
		return p.Ended()
	})
}

// TestRetimeBuildsACompositionFromTrackRanges pins the item a retime
// makes: the span inserted is each track's own timeRange, which a track
// knows once the asset loaded, rather than a duration read from the item
// (already squeezed, indefinite until ready) or from the asset (loaded
// asynchronously: reading it on SetRate's thread loads it there).
func TestRetimeBuildsACompositionFromTrackRanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rgb.mp4")
	if err := os.WriteFile(path, rgbMP4, 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := newEngine(source{url: fileURL(path), path: path})
	if err != nil {
		t.Fatal(err)
	}
	e := eng.(*avEngine)
	t.Cleanup(func() { _ = e.Close() })
	// A retime to 3x: the composition takes the tracks' ranges.
	e.mu.Lock()
	before := e.item
	made := e.setItem(1.0 / 3)
	e.mu.Unlock()
	if made == 0 {
		t.Fatal("no item for a 3x timeline: the tracks had no range")
	}
	defer send(made, "release")
	if made == before {
		t.Fatal("the item is the same one: the timeline was not squeezed")
	}
	if d, ok := msgCMTime(send(made, "asset"), sel("duration")).duration(); !ok || d <= 0 {
		t.Fatalf("the composition has no duration (%v, %v): the tracks were not inserted", d, ok)
	}
}
