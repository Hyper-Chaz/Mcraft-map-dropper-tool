package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// One file with everything in it: worlds, what's built in them, the library, what's kept to undo, saved areas, buttons
// and places. Android doesn't back this app up, so without it a lost phone, or taking the app off, loses the lot.
// Keys for AI services and anything to do with signing in are never put in.

const (
	backupNote = "mapdrop-backup.json"
	backupKind = 1
)

// backupInfo describes a backup, so it can be shown before it's used.
type backupInfo struct {
	Kind    int      `json:"kind"`
	Version string   `json:"version"`
	At      int64    `json:"at"`
	Worlds  []string `json:"worlds"`
	Builds  int      `json:"builds"`
	Library int      `json:"library"`
	Saves   int      `json:"saves"`
}

// kept says which of the studio's files go in a backup.
func keptFile(name string) bool {
	name = filepath.ToSlash(name)
	switch {
	case name == "worlds.json", name == "library.json", name == "config.json", name == "shots.json", name == "draft.json":
		return true
	case strings.HasSuffix(name, ".tmp"), strings.HasPrefix(name, "plan-"): // steps that are worked out again
		return false
	case strings.HasPrefix(name, "lib/"), strings.HasPrefix(name, "saved-"), strings.HasPrefix(name, "shot-"), strings.HasPrefix(name, "past-"):
		return true
	}
	return false
}

func (s *studio) info() backupInfo {
	i := backupInfo{Kind: backupKind, Version: version, At: time.Now().Unix(), Library: len(s.lib), Worlds: []string{}}
	for _, w := range s.W {
		i.Worlds = append(i.Worlds, w.Name)
		i.Builds += len(w.Items)
	}
	for _, x := range s.shots {
		if x.Why == "" {
			i.Saves++
		}
	}
	return i
}

// backup writes the file and gives its name in our folder, and the name to suggest for it.
func (s *studio) backup() (string, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on || s.busy.Load() {
		return "", "", errors.New("Brickie is busy. Pause him, then make the backup.")
	}
	if len(s.W) == 0 {
		s.world()
	}
	s.save()
	old, _ := filepath.Glob(filepath.Join(s.a.dir, "export-*"))
	for _, f := range old {
		_ = os.Remove(f)
	}
	name := "MapDrop backup " + time.Now().Format("2 Jan 2006") + ".mapdrop"
	file := "export-backup.mapdrop"
	to := filepath.Join(s.a.dir, file)
	full := errors.New("Your phone couldn't store the backup.\nFree up some space on it, then try again.")
	f, err := os.Create(to)
	if err != nil {
		return "", "", full
	}
	z := zip.NewWriter(f)
	put := func(name string, b []byte) error {
		w, err := z.Create(name)
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	}
	b, _ := json.Marshal(s.info())
	err = put(backupNote, b)
	if err == nil {
		c := s.conf // without the keys
		c.AI.Keys = nil
		if b, err = json.Marshal(c); err == nil {
			err = put("config.json", b)
		}
	}
	if err == nil {
		err = filepath.WalkDir(s.dir, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(s.dir, p)
			if err != nil || !keptFile(rel) || rel == "config.json" {
				return err
			}
			h := &zip.FileHeader{Name: filepath.ToSlash(rel), Method: zip.Deflate}
			if strings.HasSuffix(rel, ".gz") || strings.HasSuffix(rel, ".vol") {
				h.Method = zip.Store // these are packed already
			}
			w, err := z.CreateHeader(h)
			if err != nil {
				return err
			}
			in, err := os.Open(p)
			if err != nil {
				return err
			}
			defer in.Close()
			_, err = io.Copy(w, in)
			return err
		})
	}
	if e := z.Close(); err == nil {
		err = e
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(to)
		return "", "", full
	}
	s.conf.Backed = time.Now().Unix()
	s.saveConf()
	return file, name, nil
}

var errNoBackup = errors.New("That file isn't a MapDrop backup.")

// readBackup opens the file that was picked and says what's in it.
func (s *studio) readBackup() (*zip.ReadCloser, *backupInfo, error) {
	z, err := zip.OpenReader(filepath.Join(s.a.dir, incoming))
	if err != nil {
		return nil, nil, errNoBackup
	}
	for _, f := range z.File {
		if f.Name != backupNote {
			continue
		}
		r, err := f.Open()
		if err != nil {
			break
		}
		var i backupInfo
		err = json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&i)
		r.Close()
		if err != nil || i.Kind == 0 {
			break
		}
		if i.Kind > backupKind {
			z.Close()
			return nil, nil, fmt.Errorf("That backup was made by a newer MapDrop, version %s. Update this one, then try again.", i.Version)
		}
		return z, &i, nil
	}
	z.Close()
	return nil, nil, errNoBackup
}

// unpackBackup lays a backup out in a new folder, letting in only the files a backup has.
func unpackBackup(z *zip.ReadCloser, dir string) error {
	const most = 6 << 30
	bad := errors.New("That backup is damaged, so nothing has been changed.")
	left := int64(most)
	if err := os.MkdirAll(filepath.Join(dir, "lib"), 0o755); err != nil {
		return err
	}
	for _, f := range z.File {
		if f.Name == backupNote || strings.HasSuffix(f.Name, "/") {
			continue
		}
		if f.Name != path.Clean(f.Name) || path.IsAbs(f.Name) || strings.Contains(f.Name, "..") || strings.ContainsAny(f.Name, "\\:\x00") || !keptFile(f.Name) || strings.Count(f.Name, "/") > 3 || !f.Mode().IsRegular() {
			return bad
		}
		to := filepath.Join(dir, filepath.FromSlash(f.Name))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		r, err := f.Open()
		if err != nil {
			return bad
		}
		o, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			r.Close()
			return bad
		}
		n, err := io.Copy(o, io.LimitReader(r, left+1))
		r.Close()
		if e := o.Close(); err == nil {
			err = e
		}
		if left -= n; left < 0 {
			return bad
		}
		if errors.Is(err, zip.ErrChecksum) || errors.Is(err, io.ErrUnexpectedEOF) {
			return bad
		}
		if err != nil {
			return errors.New("Your phone doesn't have room for that backup, so nothing has been changed.\nFree up some space on it, then try again.")
		}
	}
	// The plan has to open, or there's nothing to put back.
	var w struct{ Worlds []*World }
	if b, err := os.ReadFile(filepath.Join(dir, "worlds.json")); err != nil || json.Unmarshal(b, &w) != nil || len(w.Worlds) == 0 || slices.Contains(w.Worlds, nil) {
		return bad
	}
	for _, x := range w.Worlds {
		if x.ID == "" || slices.Contains(x.Items, nil) || strings.ContainsAny(x.ID, `/\.`) {
			return bad
		}
	}
	return nil
}

func (s *studio) beforeDir() string { return s.dir + "-before" }

// restoreAll puts a backup in place of everything here. What was here is kept until the next restore, to go back to.
func (s *studio) restoreAll() error {
	z, info, err := s.readBackup()
	if err != nil {
		return err
	}
	defer z.Close()
	s.mu.Lock()
	busy := s.on || s.busy.Load()
	s.mu.Unlock()
	s.a.mu.Lock()
	busy = busy || s.a.busy != "" || s.a.running
	if !busy {
		s.a.busy = "Opening the backup"
		defer s.a.say("") // after the lock below has gone
	}
	s.a.mu.Unlock()
	if busy {
		return errors.New("Brickie is busy. Pause him, then try again.")
	}
	fresh := s.dir + "-new"
	_ = os.RemoveAll(fresh)
	defer os.RemoveAll(fresh)
	if err := unpackBackup(z, fresh); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on || s.busy.Load() {
		return errors.New("Brickie is busy. Pause him, then try again.")
	}
	_ = os.RemoveAll(s.beforeDir())
	if err := os.Rename(s.dir, s.beforeDir()); err != nil {
		return err
	}
	if err := os.Rename(fresh, s.dir); err != nil {
		_ = os.Rename(s.beforeDir(), s.dir)
		return err
	}
	s.reopen()
	s.conf.Backed = info.At
	s.saveConf()
	return nil
}

// unrestore swaps back to how things were before the last restore.
func (s *studio) unrestore() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.on || s.busy.Load() {
		return errors.New("Brickie is busy. Pause him, then try again.")
	}
	if _, err := os.Stat(filepath.Join(s.beforeDir(), "worlds.json")); err != nil {
		return errors.New("There's nothing to go back to.")
	}
	tmp := s.dir + "-swap"
	_ = os.RemoveAll(tmp)
	if err := os.Rename(s.dir, tmp); err != nil {
		return err
	}
	if err := os.Rename(s.beforeDir(), s.dir); err != nil {
		_ = os.Rename(tmp, s.dir)
		return err
	}
	_ = os.Rename(tmp, s.beforeDir())
	s.reopen()
	return nil
}

// reopen reads everything again after the files were swapped. This phone's own keys and speed stay. s.mu is held.
func (s *studio) reopen() {
	keys, rate, console, picked, intro := s.conf.AI.Keys, s.conf.Rate, s.conf.Console, s.conf.Picked, s.conf.Intro
	s.W, s.Cur, s.lib, s.shots, s.conf = nil, "", nil, nil, config{}
	s.readFiles()
	s.conf.AI.Keys, s.conf.Rate, s.conf.Console, s.conf.Picked, s.conf.Intro = keys, rate, console, picked, intro
	s.done, s.ask, s.short, s.clashed, s.sunk, s.fresh, s.wary, s.twin, s.did, s.last, s.lastName, s.added = "", nil, nil, nil, nil, false, nil, nil, nil, "", "", 0
	s.prog, s.draft, s.blanks = Progress{}, nil, nil
	s.cache.forget("")
	s.drawn.forget("")
	s.deepMu.Lock()
	s.deeps = map[string]*depths{}
	s.deepMu.Unlock()
	s.guess.Lock()
	s.guesses = nil
	s.guess.Unlock()
	s.fitMu.Lock()
	s.fitted, s.edges = nil, nil
	s.fitMu.Unlock()
	s.savedMu.Lock()
	s.savedAll = nil
	s.savedMu.Unlock()
	for _, w := range s.W { // a build that was partway has no steps in the backup, so what's left of it is worked out again
		if w.Queue != nil {
			s.letGo(w)
		}
	}
	s.saveConf()
	s.save()
	go s.loadDraft()
}

// backupPost answers what the app asks about backups.
func (s *studio) backupPost(w http.ResponseWriter, r *http.Request) {
	var q struct{ Do string }
	v := map[string]any{}
	err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&q)
	if err == nil {
		switch q.Do {
		case "make":
			var f, n string
			if f, n, err = s.backup(); err == nil {
				v["file"], v["name"] = f, n
				if st, e := os.Stat(filepath.Join(s.a.dir, f)); e == nil {
					v["size"] = st.Size()
				}
			}
		case "look": // is the file that was picked a backup?
			var z *zip.ReadCloser
			var i *backupInfo
			if z, i, err = s.readBackup(); err == nil {
				z.Close()
				v["is"] = i
			} else if errors.Is(err, errNoBackup) {
				err = nil
			}
		case "restore":
			err = s.restoreAll()
		case "back":
			err = s.unrestore()
		default:
			err = errors.New("MapDrop doesn't know how to do that.")
		}
	}
	if err != nil {
		v["error"] = friendly(err)
	}
	_ = json.NewEncoder(w).Encode(v)
}

// ---- a newer MapDrop

// Newest is what the project's page on GitHub says about the latest version. Nothing about the phone or the player is
// sent to ask: it's one small public file, read when the app is opened, and at most every ten minutes.
type Newest struct {
	Version string   `json:"version"`
	Plays   string   `json:"minecraft"` // the Minecraft it's made for
	Notes   []string `json:"notes"`
	At      int64    `json:"at"` // when it was read
	APK     struct { // what the download should be
		Size int64  `json:"size"`
		Sum  string `json:"sha256"`
	} `json:"apk"`
}

const (
	newestURL = "https://raw.githubusercontent.com/Hyper-Chaz/mcraft-map-dropper-tool/main/version.json"
	apkURL    = "https://github.com/Hyper-Chaz/mcraft-map-dropper-tool/raw/main/download/MapDrop.apk"
	pageURL   = "https://github.com/Hyper-Chaz/mcraft-map-dropper-tool"
)

// outdoes says whether a is a later version than b, as in 0.16.0 and 0.15.1.
func outdoes(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(x), len(y)) {
		n := func(l []string) int {
			if i >= len(l) {
				return 0
			}
			v, err := strconv.Atoi(l[i])
			if err != nil {
				return -1
			}
			return v
		}
		if p, q := n(x), n(y); p != q {
			return p > q
		}
	}
	return false
}

var newestFrom = newestURL // a test points this somewhere else

// checkNewest reads the file, if it hasn't been read lately. now skips the wait.
func (s *studio) checkNewest(now bool) error {
	s.mu.Lock()
	off, last := s.conf.NoNews, int64(0)
	if s.conf.Newest != nil {
		last = s.conf.Newest.At
	}
	tried := s.triedNews
	if !now && (off || time.Since(time.Unix(last, 0)) < 10*time.Minute || time.Since(tried) < time.Minute) {
		s.mu.Unlock()
		return nil
	}
	s.triedNews = time.Now()
	s.mu.Unlock()
	no := errors.New("MapDrop couldn't check. See that this phone is online, then try again.")
	ctx, stop := context.WithTimeout(context.Background(), 15*time.Second)
	defer stop()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, newestFrom, nil)
	if err != nil {
		return no
	}
	p, err := http.DefaultClient.Do(r)
	if err != nil {
		return no
	}
	defer p.Body.Close()
	var n Newest
	if p.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(p.Body, 64<<10)).Decode(&n) != nil || n.Version == "" || len(n.Version) > 20 {
		return no
	}
	n.Notes = n.Notes[:min(len(n.Notes), 6)]
	for i, t := range n.Notes {
		if r := []rune(t); len(r) > 160 {
			n.Notes[i] = string(r[:160])
		}
	}
	n.At = time.Now().Unix()
	s.mu.Lock()
	s.conf.Newest = &n
	s.saveConf()
	s.mu.Unlock()
	return nil
}

// news is what the app shows about a newer version. s.mu is held.
func (s *studio) news() map[string]any {
	n := s.conf.Newest
	if n == nil || !outdoes(n.Version, version) {
		return nil
	}
	return map[string]any{"version": n.Version, "notes": n.Notes, "plays": n.Plays, "apk": apkURL, "page": pageURL, "later": s.conf.Later == n.Version}
}
