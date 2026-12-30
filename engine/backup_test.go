package main

import (
	"archive/zip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func treeOf(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			rel, _ := filepath.Rel(dir, p)
			out[rel] = string(b)
		}
		return nil
	})
	return out
}

// TestBackup saves everything to one file, opens it on another phone, and goes back again.
func TestBackup(t *testing.T) {
	a := &app{dir: t.TempDir(), account: &Account{}}
	a.studio = openStudio(a)
	s := a.studio
	m, err := makeSource(Source{Kind: "preset", ID: "cottage", Size: 1, Style: "oak"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := s.keep(m, "design", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	w := s.world()
	w.Name = "Home & away"
	w.Items = append(w.Items, &Item{ID: 1, Name: "Cottage", Src: Source{Kind: "lib", ID: e.ID}, X: 5, Z: -9, W: m.W, H: m.H, D: m.D, Base: m.Ground, Fit: 1})
	w.Next, w.Places = 2, []Place{{ID: "p", Name: "Front door", X: 1, Y: -60, Z: 2}}
	s.conf.AI = aiConf{Provider: "claude", Keys: map[string]string{"claude": "secret-key-123"}, Models: map[string]string{}}
	s.conf.Buttons = []Button{{"b", "Party", []string{"/time set night"}}}
	s.shots = []*Shot{{ID: "s1", Name: "Barn yard", World: w.ID}}
	_ = os.WriteFile(s.shotFile("s1"), []byte("packed"), 0o600)
	_ = os.WriteFile(s.savedFile(w.ID), []byte("land"), 0o600)
	_ = os.WriteFile(filepath.Join(s.dir, "stray.txt"), []byte("not ours"), 0o600)
	_ = os.WriteFile(filepath.Join(a.dir, "token.json"), []byte("sign-in"), 0o600)
	s.saveShots()
	s.saveLib()
	s.saveConf()
	file, name, err := s.backup()
	if err != nil || !strings.HasSuffix(name, ".mapdrop") {
		t.Fatal(name, err)
	}
	b, _ := os.ReadFile(filepath.Join(a.dir, file))
	z, err := zip.OpenReader(filepath.Join(a.dir, file))
	if err != nil {
		t.Fatal(err)
	}
	names := ""
	for _, f := range z.File {
		names += f.Name + " "
		r, _ := f.Open()
		c := make([]byte, f.UncompressedSize64)
		_, _ = r.Read(c)
		if strings.Contains(string(c), "secret-key") || strings.Contains(string(c), "sign-in") {
			t.Fatal(f.Name, "holds a key")
		}
	}
	z.Close()
	if strings.Contains(names, "stray") || strings.Contains(names, "token") || !strings.Contains(names, e.ID) || !strings.Contains(names, "shot-s1.gz") {
		t.Fatal("the backup holds", names)
	}

	// another phone, with things of its own
	o := &app{dir: t.TempDir(), account: &Account{}}
	o.studio = openStudio(o)
	p := o.studio
	p.world().Name = "Other phone"
	p.conf.AI.Keys = map[string]string{"openai": "its own"}
	p.conf.Console = "ps5"
	p.save()
	p.saveConf()
	was := treeOf(t, p.dir)
	send := func(s *studio, do string) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		s.serve(w, httptest.NewRequest(http.MethodPost, "/w/backup", strings.NewReader(`{"Do":"`+do+`"}`)))
		v := map[string]any{}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err, w.Body.String())
		}
		return v
	}
	_ = os.WriteFile(filepath.Join(o.dir, incoming), []byte("a map, perhaps"), 0o600)
	if v := send(p, "look"); v["is"] != nil || v["error"] != nil {
		t.Error("an ordinary file looks like", v)
	}
	if v := send(p, "restore"); v["error"] == nil {
		t.Error("an ordinary file was restored")
	}
	_ = os.WriteFile(filepath.Join(o.dir, incoming), b, 0o600)
	if v, _ := send(p, "look")["is"].(map[string]any); v["builds"] != 1.0 || v["library"] != 1.0 || v["saves"] != 1.0 {
		t.Error("the backup says", v)
	}
	if v := send(p, "restore"); v["error"] != nil {
		t.Fatal(v)
	}
	if n := p.world(); n.Name != "Home & away" || len(n.Items) != 1 || n.Items[0].Z != -9 || len(n.Places) != 1 || len(p.lib) != 1 || len(p.shots) != 1 || len(p.conf.Buttons) != 1 {
		t.Errorf("it came back as %+v", n)
	}
	if p.conf.AI.Keys["openai"] != "its own" || p.conf.AI.Keys["claude"] != "" || p.conf.Console != "ps5" {
		t.Error("this phone's own settings went:", p.conf.AI.Keys, p.conf.Console)
	}
	if m2, err := p.model(Source{Kind: "lib", ID: e.ID}, 0); err != nil || m2.W != m.W {
		t.Error("the library map won't open:", err)
	}
	if string(treeOf(t, p.dir)["saved-"+w.ID+".gz"]) != "land" {
		t.Error("what was saved of the land didn't come")
	}
	if v := send(p, "back"); v["error"] != nil || p.world().Name != "Other phone" {
		t.Fatal("couldn't go back:", v, p.world().Name)
	}
	for k, x := range was {
		if k != "config.json" && k != "worlds.json" && treeOf(t, p.dir)[k] != x {
			t.Error(k, "isn't as it was")
		}
	}

	// files made to do harm
	for _, bad := range []string{"../worlds.json", "lib/../../x", "/etc/x", "lib/a\\b", "stray.txt"} {
		f, _ := os.Create(filepath.Join(o.dir, incoming))
		z := zip.NewWriter(f)
		for n, c := range map[string]string{backupNote: `{"kind":1}`, "worlds.json": `{"worlds":[{"id":"a"}]}`, bad: "x"} {
			w, _ := z.Create(n)
			_, _ = w.Write([]byte(c))
		}
		_ = z.Close()
		_ = f.Close()
		if v := send(p, "restore"); v["error"] == nil || p.world().Name != "Other phone" {
			t.Error(bad, "got in")
		}
	}
	if _, err := os.Stat(p.dir + "-new"); err == nil {
		t.Error("a half-opened backup was left behind")
	}
}

// TestNewest checks what's said about new versions.
func TestNewest(t *testing.T) {
	for _, c := range []struct {
		a, b string
		is   bool
	}{{"0.16.0", "0.15.1", true}, {"0.9.0", "0.15.1", false}, {"0.15.1", "0.15.1", false}, {"0.15.1.1", "0.15.1", true}, {"1.0", "0.99.9", true}, {"0.16.0", "test", true}} {
		if outdoes(c.a, c.b) != c.is {
			t.Error(c)
		}
	}
	asked := 0
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		_, _ = w.Write([]byte(`{"version":"9.1.0","minecraft":"1.30.0","notes":["More"]}`))
	}))
	defer h.Close()
	newestFrom = h.URL
	defer func() { newestFrom = newestURL }()
	a := &app{dir: t.TempDir(), account: &Account{}}
	s := openStudio(a)
	if err := s.checkNewest(false); err != nil || s.news()["version"] != "9.1.0" || s.news()["later"] != false {
		t.Error(err, s.news())
	}
	_ = s.checkNewest(false)
	if asked != 1 {
		t.Error("asked", asked, "times")
	}
	s.conf.Newest.At, s.triedNews = time.Now().Add(-11*time.Minute).Unix(), time.Now().Add(-11*time.Minute)
	if _ = s.checkNewest(false); asked != 2 {
		t.Error("didn't look again when the app was opened later: asked", asked, "times")
	}
	s.conf.NoNews, s.conf.Newest, s.triedNews = true, nil, time.Time{}
	if _ = s.checkNewest(false); asked != 2 {
		t.Error("asked though it's switched off")
	}
	h.Close()
	if err := s.checkNewest(true); err == nil {
		t.Error("no word of being offline")
	}
}
