package app

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/llocal-app/crm/base/engine"

	"llocal.app/kit/identity"
)

// Four people and their agents at once, each with as many requests as they have turns, in the 256 MB the smallest app is held to.
func TestLongTextsInLittleMemory(t *testing.T) {
	h := newHarbor(t, func(*engine.Engine) {}, func(*App) {})
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(192 << 20))
	most, stop := make(chan uint64), make(chan struct{})
	go func() {
		var m runtime.MemStats
		for top := uint64(0); ; {
			runtime.ReadMemStats(&m)
			top = max(top, m.HeapInuse+m.StackInuse)
			select {
			case <-stop:
				most <- top
				return
			case <-time.After(time.Millisecond):
			}
		}
	}()
	var all sync.WaitGroup
	for _, text := range []string{strings.Repeat("**a** _b_ `c` ", 9000), "|a|b|\n|-|-|\n" + strings.Repeat("|a|b|\n", 21_000)} {
		for _, who := range []person{ada, bo, cal, dee} {
			for n := range 2 * turnsMost {
				all.Go(func() {
					raw, _ := json.Marshal(map[string]string{"markdown": text})
					r := httptest.NewRequest(http.MethodPost, "/api/rich", bytes.NewReader(raw))
					r.Header.Set(identity.Header, identity.Sign("k", h.key, identity.Claims{Subject: who.id, Audience: "harbor.example.llocal.app", Agent: []string{"", "Helper"}[n%2],
						Expires: time.Now().Add(time.Minute).Unix(), Name: who.name, Email: who.id + "@harbor.example", Owner: who.owner, Roles: []string{who.role}}))
					w := &taker{head: http.Header{}}
					if h.ServeHTTP(w, r); w.took < len(text) {
						t.Errorf("%d bytes are answered", w.took)
					}
				})
			}
		}
		all.Wait()
	}
	close(stop)
	if top := <-most; top > 256<<20 {
		t.Errorf("twenty-four long texts at once take %d MB", top>>20)
	}
}

// taker keeps nothing of what it is answered.
type taker struct {
	head http.Header
	took int
}

func (w *taker) Header() http.Header { return w.head }

func (w *taker) WriteHeader(int) {}

func (w *taker) Write(p []byte) (int, error) { w.took += len(p); return len(p), nil }

func TestWhatTheAppIsHeldTo(t *testing.T) {
	const machine = "MemTotal:       16384000 kB\nMemFree: 1 kB\n"
	for what, x := range map[string]struct {
		files map[string]string
		want  int64
	}{
		"nothing says":                       {nil, 0},
		"the machine alone":                  {map[string]string{"proc/meminfo": machine}, 16384000 << 10},
		"a container that sees only its own": {map[string]string{"proc/meminfo": machine, "proc/self/cgroup": "0::/\n", "sys/fs/cgroup/memory.max": "268435456\n"}, 256 << 20},
		"a group in a group":                 {map[string]string{"proc/meminfo": machine, "proc/self/cgroup": "0::/app.slice/one\n", "sys/fs/cgroup/app.slice/memory.max": "536870912\n", "sys/fs/cgroup/app.slice/one/memory.max": "max\n"}, 512 << 20},
		"an older kernel":                    {map[string]string{"proc/meminfo": machine, "proc/self/cgroup": "5:cpu:/x\n4:memory:/docker/one\n0::/\n", "sys/fs/cgroup/memory/docker/one/memory.limit_in_bytes": "268435456\n", "sys/fs/cgroup/memory/memory.limit_in_bytes": "9223372036854771712\n"}, 256 << 20},
	} {
		root := fstest.MapFS{}
		for name, text := range x.files {
			root[name] = &fstest.MapFile{Data: []byte(text)}
		}
		if got := heldTo(root); got != x.want {
			t.Errorf("%s: %d, want %d", what, got, x.want)
		}
	}

	defer debug.SetMemoryLimit(debug.SetMemoryLimit(100 << 20))
	t.Setenv("GOMEMLIMIT", "100MiB")
	if keepWithin(); debug.SetMemoryLimit(-1) != 100<<20 {
		t.Error("what somebody set is not kept")
	}
	t.Setenv("GOMEMLIMIT", "")
	if keepWithin(); debug.SetMemoryLimit(-1) == 100<<20 {
		t.Error("the app sets itself no limit")
	}
}
