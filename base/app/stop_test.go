package app

import (
	"context"
	"database/sql"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"testing/fstest"
	"time"

	"github.com/llocal-app/crm/base/define"
	"github.com/llocal-app/crm/base/engine"
)

const atWork = "HARBOR_AT_WORK"

// TestMain is the app itself where it is asked to be: a process of its own, for a signal to reach.
func TestMain(m *testing.M) {
	mark := os.Getenv(atWork)
	if mark == "" {
		os.Exit(m.Run())
	}
	var app *App
	started := make(chan struct{})
	Run(Spec{Name: "harbor", Title: "Harbor", Version: "1.0", Words: fstest.MapFS{"i18n/en.json": {Data: []byte("{}")}, "i18n/pl.json": {Data: []byte("{}")}},
		Parts: []func(*App){func(a *App) { app = a; close(started) }},
		Engine: []func(*engine.Engine){func(e *engine.Engine) {
			e.Define(define.App{Roles: []define.Role{{Name: "hand", May: "read"}, {Name: "viewer", May: "read"}}, Objects: []define.Object{{Name: "boat", Label: "Boat"}}})
			e.Handle("under way", func(_ context.Context, j *engine.Job) error {
				os.WriteFile(mark, nil, 0o600)
				<-app.Live.stop.Done()
				time.Sleep(500 * time.Millisecond)
				j.Done = true
				return nil
			})
			e.Start(func(ctx context.Context) error {
				if err := e.Queue(ctx, e.DB(), "under way", "", e.Now()); err != nil {
					return err
				}
				go func() {
					<-started
					<-app.stays
					e.Work(context.Background())
				}()
				return nil
			})
		}}})
}

// What the app is at as it is stopped is done, and written down, before it is gone.
func TestTheAppStopsOnceItIsDone(t *testing.T) {
	newHarbor(t, func(*engine.Engine) {}, func(*App) {}).DB.Close()
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, port, _ := net.SplitHostPort(free.Addr().String())
	free.Close()
	mark := filepath.Join(t.TempDir(), "at-work")
	c := exec.Command(os.Args[0])
	c.Env = append(os.Environ(), atWork+"="+mark, "HOST=127.0.0.1", "PORT="+port)
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	for os.IsNotExist(func() error { _, err := os.Stat(mark); return err }()) {
		time.Sleep(10 * time.Millisecond)
	}
	c.Process.Signal(syscall.SIGTERM)
	if err := c.Wait(); err != nil {
		t.Error(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(os.Getenv("LLOCAL_DATA"), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var left int
	if err := db.QueryRow(`SELECT count(*) FROM job WHERE kind = 'under way'`).Scan(&left); err != nil || left != 0 {
		t.Errorf("the work it was at is left undone: %d, %v", left, err)
	}
}
