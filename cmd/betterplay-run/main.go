// betterplay-run wraps a game: "betterplay-run %command%" in Steam's launch
// options. It switches the boost on, measures frames and cleans up after.
// Whatever goes wrong on our side, the game still starts.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"betterplay/internal/gaming"
)

const helperPath = "/usr/lib/betterplay/betterplay-helper"

func main() {
	if len(os.Args) < 2 {
		os.Stderr.WriteString("usage: betterplay-run <game command>\nIn Steam, set the launch options to: betterplay-run %command%\n")
		os.Exit(2)
	}
	os.Exit(run(os.Args[1:]))
}

func run(command []string) int {
	id := os.Getenv("SteamAppId")
	if id == "" {
		id = filepath.Base(command[0])
	}
	record := gaming.Run{Game: id, Time: time.Now()}
	var notes []string
	config, err := gaming.LoadConfig(id)
	if err != nil {
		notes = append(notes, "settings could not be read: "+err.Error())
	}

	if gaming.ShouldBoost(config, gaming.Runs(id)) && len(config.Boosts) > 0 {
		stop, err := boost(config.Boosts)
		if err != nil {
			notes = append(notes, "boost failed: "+err.Error())
		} else {
			defer stop()
			record.Boosted, record.Boosts = true, config.Boosts
		}
	}

	logs := ""
	hud, err := exec.LookPath("mangohud")
	if err == nil {
		logs, err = os.MkdirTemp("", "betterplay-")
	}
	if err == nil {
		defer os.RemoveAll(logs)
		command = append([]string{hud}, command...)
		// MangoHud logs nothing with no_display, so a small FPS counter stays visible.
		os.Setenv("MANGOHUD_CONFIG", "fps_only,autostart_log=1,log_interval=0,output_folder="+logs)
	} else {
		notes = append(notes, "frames were not measured: MangoHud is not installed")
	}

	game := exec.Command(command[0], command[1:]...)
	game.Stdin, game.Stdout, game.Stderr = os.Stdin, os.Stdout, os.Stderr
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	if err := game.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "betterplay-run:", err)
		return 127
	}
	go func() {
		for s := range signals {
			game.Process.Signal(s)
		}
	}()
	err = game.Wait()

	if logs != "" {
		if ms := longestLog(logs); ms != nil {
			record.Measure(ms)
		} else {
			notes = append(notes, "MangoHud recorded no frames")
		}
	}
	record.Note = strings.Join(notes, "; ")
	if err := gaming.AddRun(record); err != nil {
		fmt.Fprintln(os.Stderr, "betterplay-run: could not save this run:", err)
	}

	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if exit.ExitCode() < 0 {
			return 128 + int(exit.Sys().(syscall.WaitStatus).Signal())
		}
		return exit.ExitCode()
	}
	return 0
}

// longestLog skips the short logs that launchers leave behind.
func longestLog(dir string) []float64 {
	var best []float64
	files, _ := filepath.Glob(dir + "/*.csv")
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil || strings.HasSuffix(path, "_summary.csv") {
			continue
		}
		if ms, err := gaming.ParseLog(f); err == nil && len(ms) > len(best) {
			best = ms
		}
		f.Close()
	}
	return best
}

// boost starts the root helper, which undoes everything once stop is called or
// this process dies, because either closes its stdin.
func boost(ids []string) (stop func(), err error) {
	body, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	// No text password prompt: it would hang a game started from Steam.
	cmd := exec.Command("pkexec", "--disable-internal-agent", helperPath, "game")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // Ctrl+C is for the game
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	stop = func() { in.Close(); cmd.Wait() }
	if _, err := in.Write(append(body, '\n')); err != nil {
		stop()
		return nil, errors.New(strings.TrimSpace(stderr.String()))
	}
	ready := make(chan bool, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		ready <- line == "ready\n"
	}()
	select {
	case ok := <-ready:
		if ok {
			return stop, nil
		}
	case <-time.After(5 * time.Second):
		in.Close()
		return nil, errors.New("the helper did not answer")
	}
	stop()
	return nil, errors.New(strings.TrimSpace(stderr.String()))
}
