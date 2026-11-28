package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/ssh"
	"charm.land/wish/v2"
	"charm.land/wish/v2/activeterm"
	"charm.land/wish/v2/bubbletea"
)

// serve runs the ssh server until it is interrupted. anyone who can reach
// addr can play: there are no accounts.
func Serve(addr, keyPath string) error {
	if err := os.MkdirAll(filepath.Dir(keyPath), 0o700); err != nil {
		return err
	}
	hub := NewHub()
	var open atomic.Int32
	srv, err := wish.NewServer(
		wish.WithAddress(addr),
		wish.WithHostKeyPath(keyPath),
		wish.WithIdleTimeout(10*time.Minute),
		wish.WithMaxTimeout(3*time.Hour),
		wish.WithMiddleware(
			bubbletea.Middleware(func(sess ssh.Session) (tea.Model, []tea.ProgramOption) {
				s := newSession(hub, sess.User())
				// a dropped connection has to free the seat too
				go func() {
					<-sess.Context().Done()
					hub.Leave(s.me)
				}()
				return s, bubbletea.MakeOptions(sess)
			}),
			activeterm.Middleware(),
			// runs first: turn people away before giving them a program
			func(next ssh.Handler) ssh.Handler {
				return func(sess ssh.Session) {
					if open.Add(1) > maxSessions {
						open.Add(-1)
						wish.Fatalln(sess, "kickoff: the server is full, try again later")
						return
					}
					defer open.Add(-1)
					next(sess)
				}
			},
		),
	)
	if err != nil {
		return err
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	fmt.Printf("kickoff is listening on %s, host key in %s\n", addr, keyPath)
	select {
	case err := <-failed:
		return err
	case <-stop:
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
		return err
	}
	return nil
}
