package optimization

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Engine applies tweaks as transactions. Originals are journaled to disk
// before the first write, so a crash can always be undone.
type Engine struct {
	Root     string // prefix for /sys and /proc, empty outside tests
	StateDir string
	BootFile string // systemd-tmpfiles config that reapplies persistent tweaks

	kernel func(path, value string) error // tests: stands in for kernel side effects
}

func System() *Engine {
	return &Engine{StateDir: "/var/lib/betterplay", BootFile: "/etc/tmpfiles.d/betterplay.conf"}
}

type Change struct {
	ID    string `json:"id"`
	Value string `json:"value"`
}

type Write struct {
	Tweak string `json:"tweak"`
	Path  string `json:"path"`
	Old   string `json:"old"`
	New   string `json:"new"`
}

type entry struct {
	Tweak    string `json:"tweak"`
	Original string `json:"original"`
	Applied  string `json:"applied"`
	Persist  bool   `json:"persist"`
}

type Record struct {
	Time   time.Time `json:"time"`
	Action string    `json:"action"` // apply, restore, recover
	Writes []Write   `json:"writes"`
	Error  string    `json:"error,omitempty"`
}

type journal struct {
	Boot    string           `json:"boot"`
	Entries map[string]entry `json:"entries"` // by path
	Pending []Write          `json:"pending,omitempty"`
	Game    int              `json:"game,omitempty"` // helper process holding a game boost
	History []Record         `json:"history"`
}

type State struct {
	Tweak
	Current     string `json:"current"`
	Original    string `json:"original"`
	Applied     string `json:"applied"`
	Changed     bool   `json:"changed"`
	Persist     bool   `json:"persist"`
	Recommended string `json:"recommended"`
	Reason      string `json:"reason"`
	Unavailable string `json:"unavailable"`
	Manager     string `json:"manager"` // running daemon that may overwrite this setting
}

type Overview struct {
	Tweaks      []State  `json:"tweaks"`
	History     []Record `json:"history"`
	Interrupted bool     `json:"interrupted"`
	GameRunning bool     `json:"gameRunning"`
	CanPersist  bool     `json:"canPersist"`
}

func (e *Engine) Overview() (Overview, error) {
	j, err := e.load()
	if err != nil {
		return Overview{}, err
	}
	running := processNames(e.Root)
	game := j.Game != 0 && exists(fmt.Sprintf("%s/proc/%d", e.Root, j.Game))
	ov := Overview{History: j.History, GameRunning: game, Interrupted: len(j.Pending) > 0 && !game, CanPersist: e.canPersist()}
	for _, t := range Tweaks(e.Root) {
		ov.Tweaks = append(ov.Tweaks, e.state(t, j, running))
	}
	return ov, nil
}

func (e *Engine) state(t Tweak, j *journal, running map[string]bool) State {
	s := State{Tweak: t}
	paths := t.paths(e.Root)
	s.Unavailable = e.unavailable(t, paths)
	if len(paths) == 0 {
		return s
	}
	s.Current = e.common(paths, func(p string) string { return readValue(e.Root + p) })
	if _, ok := j.Entries[paths[0]]; ok {
		s.Changed = true
		s.Original = e.common(paths, func(p string) string { return j.Entries[p].Original })
		s.Applied = e.common(paths, func(p string) string { return j.Entries[p].Applied })
		s.Persist = j.Entries[paths[0]].Persist
	}
	if t.recommend != nil && s.Unavailable == "" {
		s.Recommended, s.Reason = t.recommend(e.Root, t)
	}
	for _, m := range t.managers {
		if running[m[:min(len(m), 15)]] { // the kernel truncates process names to 15 bytes
			s.Manager = m
			break
		}
	}
	return s
}

func (e *Engine) common(paths []string, get func(string) string) string {
	first := get(paths[0])
	for _, p := range paths[1:] {
		if get(p) != first {
			return "mixed"
		}
	}
	return first
}

func (e *Engine) unavailable(t Tweak, paths []string) string {
	if len(paths) == 0 {
		return "This kernel, driver or hardware does not provide " + t.glob + "."
	}
	for _, p := range paths {
		info, err := os.Stat(e.Root + p)
		if err != nil || info.Mode().Perm()&0o200 == 0 {
			return "The kernel exposes this setting as read-only."
		}
		cur := readValue(e.Root + p)
		if cur == "" {
			return "The kernel does not report a current value, so it could not be restored."
		}
		if t.unavailable != nil {
			if why := t.unavailable(e.Root, cur); why != "" {
				return why
			}
		}
	}
	return ""
}

// Preview validates changes and lists the writes they need, without writing.
func (e *Engine) Preview(changes []Change) ([]Write, error) {
	want := map[string]string{}
	for _, c := range changes {
		if _, dup := want[c.ID]; dup {
			return nil, fmt.Errorf("%s is listed twice", c.ID)
		}
		want[c.ID] = c.Value
	}
	var writes []Write
	// Registry order matters: the governor decides which EPP values are legal.
	for _, t := range Tweaks(e.Root) {
		value, ok := want[t.ID]
		if !ok {
			continue
		}
		delete(want, t.ID)
		paths := t.paths(e.Root)
		if why := e.unavailable(t, paths); why != "" {
			return nil, fmt.Errorf("%s: %s", t.Name, why)
		}
		if err := t.Validate(value); err != nil {
			return nil, err
		}
		for _, p := range paths {
			writes = append(writes, Write{t.ID, p, readValue(e.Root + p), value})
		}
	}
	for id := range want {
		return nil, fmt.Errorf("unknown tweak %q", id)
	}
	return writes, nil
}

// Apply makes all changes or none.
func (e *Engine) Apply(changes []Change, persist bool) error {
	return e.locked(func(j *journal) error {
		writes, err := e.Preview(changes)
		if err != nil {
			return err
		}
		if len(writes) == 0 {
			return errors.New("no changes given")
		}
		if persist && !e.canPersist() {
			return errors.New("keeping changes after a reboot needs systemd-tmpfiles, which this system does not have")
		}
		side := e.linkedWrites(writes)
		j.Pending = append(slices.Clone(writes), side...)
		if err := e.save(j); err != nil {
			return err
		}

		for _, w := range writes {
			if err = e.write(w.Path, w.New); err != nil {
				break
			}
		}
		if err != nil {
			err = errors.Join(err, e.undo(j.Pending))
			j.Pending = nil
			j.record("apply", writes, err)
			return errors.Join(err, e.save(j))
		}
		for _, w := range side {
			w.New = readValue(e.Root + w.Path)
			if w.New != w.Old {
				writes = append(writes, w)
			}
		}
		for _, w := range writes {
			en, seen := j.Entries[w.Path]
			if !seen {
				en.Original = w.Old
			}
			en.Tweak, en.Applied, en.Persist = w.Tweak, w.New, persist
			j.Entries[w.Path] = en
		}
		if err := e.writeBootFile(j); err != nil {
			return err // Pending is still on disk, so the next run undoes this.
		}
		j.Pending = nil
		j.record("apply", writes, nil)
		return e.save(j)
	})
}

// Restore returns tweaks to their original values. No IDs means all of them.
func (e *Engine) Restore(ids []string) error {
	return e.locked(func(j *journal) error {
		all := len(ids) == 0
		var writes []Write
		var errs []error
		tweaks := Tweaks(e.Root)
		for _, t := range tweaks {
			if slices.Contains(ids, t.ID) {
				ids = append(ids, t.linked...)
			}
		}
		for _, t := range tweaks {
			if !all && !slices.Contains(ids, t.ID) {
				continue
			}
			for _, p := range t.paths(e.Root) {
				en, ok := j.Entries[p]
				if !ok {
					continue
				}
				w := Write{t.ID, p, readValue(e.Root + p), en.Original}
				if err := e.write(p, en.Original); err != nil {
					errs = append(errs, err)
					continue
				}
				writes = append(writes, w)
				delete(j.Entries, p)
			}
		}
		for p, en := range j.Entries {
			if (all || slices.Contains(ids, en.Tweak)) && !exists(e.Root+p) {
				delete(j.Entries, p) // device is gone, nothing left to restore
			}
		}
		errs = append(errs, e.writeBootFile(j))
		err := errors.Join(errs...)
		if len(writes) > 0 || err != nil {
			j.record("restore", writes, err)
		}
		return errors.Join(err, e.save(j))
	})
}

// Boost sets the given tweaks to their game value, calls ready, and puts the
// previous values back once done closes. The change stays in Pending the whole
// time, so if this process is killed the next run undoes it.
func (e *Engine) Boost(ids []string, ready func(), done <-chan struct{}) error {
	return e.locked(func(j *journal) error {
		var changes []Change
		for _, t := range Tweaks(e.Root) {
			name, _, _ := strings.Cut(t.ID, "@")
			if t.Game == "" || !slices.Contains(ids, name) || e.unavailable(t, t.paths(e.Root)) != "" {
				continue
			}
			changes = append(changes, Change{t.ID, t.Game})
		}
		writes, err := e.Preview(changes)
		if err != nil {
			return err
		}
		writes = slices.DeleteFunc(writes, func(w Write) bool { return w.Old == w.New })
		j.Pending, j.Game = append(slices.Clone(writes), e.linkedWrites(writes)...), os.Getpid()
		if err := e.save(j); err != nil {
			return err
		}
		for _, w := range writes {
			if err = e.write(w.Path, w.New); err != nil {
				break
			}
		}
		if err == nil {
			ready()
			<-done
		}
		if undo := e.undo(j.Pending); undo != nil {
			return errors.Join(err, undo) // still in Pending, so the next run retries
		}
		j.Pending, j.Game = nil, 0
		return errors.Join(err, e.save(j))
	})
}

// locked serializes helpers and first undoes any transaction a crash cut short.
func (e *Engine) locked(f func(*journal) error) error {
	if err := os.MkdirAll(e.StateDir, 0o755); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(e.StateDir, "lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("a game boost or another change is active; try again when it ends")
	}
	j, err := e.load()
	if err != nil {
		return err
	}
	if len(j.Pending) > 0 {
		err := e.undo(j.Pending)
		j.record("recover", j.Pending, err)
		if err != nil {
			return fmt.Errorf("could not undo an interrupted change: %w", err)
		}
		j.Pending, j.Game = nil, 0
		if err := errors.Join(e.writeBootFile(j), e.save(j)); err != nil {
			return err
		}
	}
	return f(j)
}

// linkedWrites snapshots settings the kernel will change as a side effect.
func (e *Engine) linkedWrites(writes []Write) []Write {
	planned := map[string]bool{}
	changed := map[string]bool{}
	for _, w := range writes {
		planned[w.Path] = true
		changed[w.Tweak] = true
	}
	tweaks := Tweaks(e.Root)
	var out []Write
	for _, t := range tweaks {
		if !changed[t.ID] {
			continue
		}
		for _, l := range tweaks {
			if !slices.Contains(t.linked, l.ID) {
				continue
			}
			for _, p := range l.paths(e.Root) {
				if !planned[p] {
					v := readValue(e.Root + p)
					out = append(out, Write{l.ID, p, v, v})
				}
			}
		}
	}
	return out
}

// undo writes the old values in plan order, which keeps governor before EPP.
func (e *Engine) undo(writes []Write) error {
	var errs []error
	for _, w := range writes {
		if exists(e.Root+w.Path) && readValue(e.Root+w.Path) != w.Old {
			errs = append(errs, e.write(w.Path, w.Old))
		}
	}
	return errors.Join(errs...)
}

// write sets a value and reads it back, because the kernel may ignore or clamp it.
func (e *Engine) write(path, value string) error {
	f, err := os.OpenFile(e.Root+path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(value)
	if err = errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("kernel rejected %q: %w", value, err)
	}
	if e.kernel != nil {
		if err := e.kernel(path, value); err != nil {
			return err
		}
	}
	if got := readValue(e.Root + path); got != value {
		return fmt.Errorf("%s: wrote %q but the kernel reports %q", path, value, got)
	}
	return nil
}

func (e *Engine) load() (*journal, error) {
	j := &journal{}
	b, err := os.ReadFile(filepath.Join(e.StateDir, "journal.json"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		if err := json.Unmarshal(b, j); err != nil {
			return nil, fmt.Errorf("rollback journal is damaged: %w", err)
		}
	}
	if j.Entries == nil {
		j.Entries = map[string]entry{}
	}
	if boot := readRaw(e.Root + "/proc/sys/kernel/random/boot_id"); j.Boot != boot {
		// A reboot already reset everything that was not persistent.
		j.Boot = boot
		j.Pending = nil
		for p, en := range j.Entries {
			if !en.Persist {
				delete(j.Entries, p)
			}
		}
	}
	return j, nil
}

func (e *Engine) save(j *journal) error {
	b, err := json.Marshal(j)
	if err != nil {
		return err
	}
	return writeAtomic(filepath.Join(e.StateDir, "journal.json"), b)
}

func (j *journal) record(action string, writes []Write, err error) {
	r := Record{Time: time.Now(), Action: action, Writes: writes}
	if err != nil {
		r.Error = err.Error()
	}
	j.History = append(j.History, r)
}

// writeBootFile lists persistent values for systemd-tmpfiles.
// shortcut: device paths such as card1 can be renumbered between boots; switch to udev rules if that bites.
func (e *Engine) writeBootFile(j *journal) error {
	var lines []string
	// Registry order keeps the governor ahead of EPP; tmpfiles handles paths in file order.
	for _, t := range Tweaks(e.Root) {
		for _, p := range t.paths(e.Root) {
			if en, ok := j.Entries[p]; ok && en.Persist {
				lines = append(lines, "w "+p+" - - - - "+en.Applied)
			}
		}
	}
	if len(lines) == 0 {
		if err := os.Remove(e.BootFile); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeAtomic(e.BootFile, []byte("# Written by BetterPlay. Use the app to change it.\n"+strings.Join(lines, "\n")+"\n"))
}

func (e *Engine) canPersist() bool { return exists(filepath.Dir(e.BootFile)) }

func writeAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".betterplay-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Chmod(0o644), f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func processNames(root string) map[string]bool {
	names := map[string]bool{}
	files, _ := filepath.Glob(root + "/proc/[0-9]*/comm")
	for _, f := range files {
		names[readRaw(f)] = true
	}
	return names
}
