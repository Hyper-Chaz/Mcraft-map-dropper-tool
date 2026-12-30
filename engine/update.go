package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Updating from inside the app. The engine downloads the new version from the project's page and checks it arrived whole.
// The Android side then hands it to the phone, which asks the player, and only takes it if it's signed with the same key as
// the version that's there.

var apkFrom = apkURL // a test points this somewhere else

// fetching is an update on its way here.
type fetching struct {
	mu       sync.Mutex
	on       bool
	done, of int64
	file     string // the finished download, in the app's own folder
	err      string
}

const updateMax = 90 << 20

var (
	updateNo   = regexp.MustCompile(`^\d{1,4}(\.\d{1,4}){1,3}$`)
	updateFile = regexp.MustCompile(`^update-(\d{1,4}(?:\.\d{1,4}){1,3})\.apk$`)

	errBuilding = errors.New("Brickie is building. You can update when he's finished.")
	errEarly    = errors.New("GitHub is still catching up with this update, so give it a few minutes.")
	errLost     = errors.New("The download stopped part way. See that this phone is online.")
)

// tidyUpdates clears away downloads that have been installed or never finished.
func (s *studio) tidyUpdates() {
	l, _ := filepath.Glob(filepath.Join(s.a.dir, "update*"))
	for _, f := range l {
		if m := updateFile.FindStringSubmatch(filepath.Base(f)); m == nil && filepath.Base(f) == "update.part" || m != nil && !outdoes(m[1], version) {
			_ = os.Remove(f)
		}
	}
}

// fetchUpdate downloads the newest version, unless it's here already.
func (s *studio) fetchUpdate() {
	f := &s.fetch
	f.mu.Lock()
	if f.on {
		f.mu.Unlock()
		return
	}
	f.on, f.done, f.of, f.file, f.err = true, 0, 0, "", ""
	f.mu.Unlock()
	go func() {
		name, err := s.download()
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.on = false; err != nil {
			f.err = friendly(err)
			return
		}
		f.file = name
	}()
}

func (s *studio) download() (string, error) {
	s.mu.Lock()
	n, on := s.conf.Newest, s.on
	s.mu.Unlock()
	switch {
	case on:
		return "", errBuilding
	case n == nil || !outdoes(n.Version, version) || !updateNo.MatchString(n.Version):
		return "", errors.New("There isn't a newer version to download.")
	}
	name := "update-" + n.Version + ".apk"
	to, part := filepath.Join(s.a.dir, name), filepath.Join(s.a.dir, "update.part")
	if sum, err := sumOf(to); err == nil && n.APK.Sum != "" && strings.EqualFold(sum, n.APK.Sum) {
		return name, nil
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	stall := time.AfterFunc(30*time.Second, stop) // put off each time some of it arrives
	defer stall.Stop()
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, apkFrom, nil)
	if err != nil {
		return "", errLost
	}
	p, err := http.DefaultClient.Do(r)
	if err != nil {
		return "", errLost
	}
	defer p.Body.Close()
	if p.StatusCode != http.StatusOK {
		return "", errEarly
	}
	of := n.APK.Size
	if of <= 0 {
		of = p.ContentLength
	}
	w, err := os.Create(part)
	if err != nil {
		return "", err
	}
	defer os.Remove(part)
	defer w.Close()
	h, b, done := sha256.New(), make([]byte, 64<<10), int64(0)
	for {
		k, err := p.Body.Read(b)
		if k > 0 {
			stall.Reset(30 * time.Second)
			if done += int64(k); done > updateMax {
				return "", errEarly
			}
			h.Write(b[:k])
			if _, err := w.Write(b[:k]); err != nil {
				return "", errors.New("There isn't enough room on this phone for the update.")
			}
			s.fetch.mu.Lock()
			s.fetch.done, s.fetch.of = done, max(of, done)
			s.fetch.mu.Unlock()
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", errLost
		}
	}
	if sum := hex.EncodeToString(h.Sum(nil)); n.APK.Sum != "" && !strings.EqualFold(sum, n.APK.Sum) || done < 1000 {
		return "", errEarly // most likely the version before, as the two files don't always change at the same moment
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return name, os.Rename(part, to)
}

func sumOf(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// updatePost starts the download, says how far it's got, or throws away one the phone wouldn't take.
func (s *studio) updatePost(w http.ResponseWriter, r *http.Request) {
	var q struct{ Do string }
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<10)).Decode(&q)
	f := &s.fetch
	switch q.Do {
	case "get":
		s.fetchUpdate()
	case "drop":
		f.mu.Lock()
		if updateFile.MatchString(f.file) {
			_ = os.Remove(filepath.Join(s.a.dir, f.file))
		}
		f.file = ""
		f.mu.Unlock()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = json.NewEncoder(w).Encode(map[string]any{"on": f.on, "done": f.done, "of": f.of, "file": f.file, "error": f.err, "wait": f.err == friendly(errBuilding)})
}
