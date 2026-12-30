package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestUpdate downloads an update, and checks what happens when it's the wrong file, cut short, or comes during a build.
func TestUpdate(t *testing.T) {
	good := bytes.Repeat([]byte("PK a new MapDrop "), 40000)
	sum := sha256.Sum256(good)
	send, asked := good, 0
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		if send == nil {
			w.Header().Set("Content-Length", "500000")
			_, _ = w.Write(good[:9000])
			return
		}
		_, _ = w.Write(send)
	}))
	defer h.Close()
	apkFrom = h.URL
	defer func() { apkFrom = apkURL }()
	was := version
	version = "0.16.4"
	defer func() { version = was }()
	a := &app{dir: t.TempDir(), account: &Account{}}
	for _, f := range []string{"update-0.16.4.apk", "update-0.16.3.apk", "update.part", "update-9.0.0.apk"} {
		_ = os.WriteFile(filepath.Join(a.dir, f), []byte("x"), 0o600)
	}
	s := openStudio(a)
	if l, _ := filepath.Glob(filepath.Join(a.dir, "update*")); len(l) != 1 || filepath.Base(l[0]) != "update-9.0.0.apk" {
		t.Error("left over:", l)
	}
	get := func() (string, string) {
		s.fetchUpdate()
		for range 200 {
			time.Sleep(10 * time.Millisecond)
			s.fetch.mu.Lock()
			on, file, err := s.fetch.on, s.fetch.file, s.fetch.err
			s.fetch.mu.Unlock()
			if !on {
				return file, err
			}
		}
		return "", "never finished"
	}
	if _, err := get(); err == "" {
		t.Error("downloaded with nothing newer known")
	}
	n := &Newest{Version: "0.17.0"}
	n.APK.Size, n.APK.Sum = int64(len(good)), hex.EncodeToString(sum[:])
	s.conf.Newest = n
	send = []byte("PK the old one")
	if f, err := get(); f != "" || err != friendly(errEarly) {
		t.Error("took the wrong file:", f, err)
	}
	send = nil
	if f, err := get(); f != "" || err != friendly(errLost) {
		t.Error("took half a file:", f, err)
	}
	s.on = true
	if f, err := get(); f != "" || err != friendly(errBuilding) {
		t.Error("updated during a build:", f, err)
	}
	s.on, send = false, good
	f, err := get()
	if b, _ := os.ReadFile(filepath.Join(a.dir, f)); err != "" || f != "update-0.17.0.apk" || !bytes.Equal(b, good) {
		t.Error("the download isn't right:", f, err, len(b))
	}
	k := asked
	if f, err := get(); f == "" || err != "" || asked != k {
		t.Error("downloaded it twice:", f, err, asked-k)
	}
	n.Version = "../../0.18.0"
	if f, _ := get(); f != "" {
		t.Error("used a bad name:", f)
	}
	if _, err := os.Stat(filepath.Join(a.dir, "update.part")); err == nil {
		t.Error("left the unfinished file")
	}
}
