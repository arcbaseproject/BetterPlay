// betterplay-helper is the only part of BetterPlay that runs as root. It reads
// one JSON request from stdin and accepts nothing but tweak IDs and values
// that the compiled-in registry allows.
//
// "betterplay-helper game" needs no password (see the polkit policy). It can
// only switch on the fixed game values, and undoes them when stdin closes,
// which also happens if the caller crashes.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"betterplay/internal/optimization"
)

type request struct {
	Op      string                `json:"op"`
	Changes []optimization.Change `json:"changes"`
	IDs     []string              `json:"ids"`
	Persist bool                  `json:"persist"`
}

func main() {
	do := run
	if slices.Equal(os.Args[1:], []string{"game"}) {
		do = game
	} else if len(os.Args) > 1 {
		do = func(io.Reader) error { return fmt.Errorf("unknown arguments") }
	}
	if err := do(os.Stdin); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(in io.Reader) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("betterplay-helper must run as root")
	}
	var r request
	dec := json.NewDecoder(io.LimitReader(in, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return fmt.Errorf("bad request: %w", err)
	}
	e := optimization.System()
	switch r.Op {
	case "apply":
		return e.Apply(r.Changes, r.Persist)
	case "restore":
		return e.Restore(r.IDs)
	}
	return fmt.Errorf("unknown operation %q", r.Op)
}

func game(in io.Reader) error {
	if os.Geteuid() != 0 {
		return fmt.Errorf("betterplay-helper must run as root")
	}
	var ids []string
	dec := json.NewDecoder(io.LimitReader(in, 1<<16))
	if err := dec.Decode(&ids); err != nil {
		return fmt.Errorf("bad request: %w", err)
	}
	done := make(chan struct{})
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	signal.Ignore(syscall.SIGPIPE) // a vanished caller must not stop the undo
	go func() {
		closed := make(chan struct{})
		go func() { io.Copy(io.Discard, in); close(closed) }()
		select {
		case <-closed:
		case <-stop:
		}
		close(done)
	}()
	return optimization.System().Boost(ids, func() { fmt.Println("ready") }, done)
}
