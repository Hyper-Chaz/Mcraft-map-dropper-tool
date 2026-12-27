package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// aiStandIn answers like each of the real services, in their own streaming formats.
type aiStandIn struct {
	mu    sync.Mutex
	last  map[string]any
	heads http.Header
	path  string
	mode  string // what to do next: "", cut, quota, busy, refuse
	text  string
	slow  time.Duration
}

func (a *aiStandIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	a.heads, a.path = r.Header.Clone(), r.URL.String()
	mode, text := a.mode, a.text
	a.mu.Unlock()
	which := strings.Split(r.URL.Path, "/")[1]
	key := r.Header.Get("x-api-key") + strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") + r.Header.Get("x-goog-api-key")
	bad := func(code int, s string) { w.WriteHeader(code); _, _ = io.WriteString(w, s) }
	if key != "good-key" {
		if which == "gemini" {
			bad(400, `{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}`)
		} else {
			bad(401, `{"error":{"message":"Incorrect API key provided","type":"invalid_request_error"}}`)
		}
		return
	}
	if r.Method == "GET" {
		switch which {
		case "claude":
			_, _ = io.WriteString(w, `{"data":[{"type":"model","id":"claude-haiku-5-5","display_name":"Claude Haiku 5.5","line":"haiku","max_tokens":128000,"created_at":"2026-09-01T00:00:00Z"},{"type":"model","id":"claude-opus-5-6","display_name":"Claude Opus 5.6","line":"opus","max_tokens":128000,"created_at":"2026-11-01T00:00:00Z"}],"has_more":false}`)
		case "gemini":
			_, _ = io.WriteString(w, `{"models":[{"name":"models/gemini-3.7-flash","displayName":"Gemini 3.7 Flash","outputTokenLimit":65536,"supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-3.5-pro","displayName":"Gemini 3.5 Pro","outputTokenLimit":65536,"supportedGenerationMethods":["generateContent"]},{"name":"models/gemini-embedding","supportedGenerationMethods":["embedContent"]}]}`)
		default:
			_, _ = io.WriteString(w, `{"data":[{"id":"gpt-6-mini","created":5},{"id":"gpt-6.2-astra","created":4},{"id":"gpt-4o-audio-preview","created":3},{"id":"text-embedding-3","created":9}]}`)
		}
		return
	}
	var q map[string]any
	_ = json.NewDecoder(r.Body).Decode(&q)
	a.mu.Lock()
	a.last = q
	a.mu.Unlock()
	switch mode {
	case "quota":
		bad(400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the API."}}`)
		return
	case "busy":
		bad(529, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	send := func(ev string, v any) {
		b, _ := json.Marshal(v)
		if ev != "" {
			fmt.Fprintf(w, "event: %s\n", ev)
		}
		fmt.Fprintf(w, "data: %s\n\n", b)
		w.(http.Flusher).Flush()
	}
	type m = map[string]any
	if which == "claude" {
		send("message_start", m{"type": "message_start", "message": m{"content": []int{}}})
		send("content_block_delta", m{"type": "content_block_delta", "index": 0, "delta": m{"type": "thinking_delta", "thinking": "hm"}})
		send("ping", m{"type": "ping"})
	}
	if mode == "cut" {
		text = text[:len(text)*2/3]
	}
	for i := 0; i < len(text); i += 180 {
		p := text[i:min(len(text), i+180)]
		time.Sleep(a.slow)
		switch which {
		case "claude":
			send("content_block_delta", m{"type": "content_block_delta", "index": 1, "delta": m{"type": "text_delta", "text": p}})
		case "openai":
			send("response.output_text.delta", m{"type": "response.output_text.delta", "delta": p, "output_index": 0})
		case "gemini":
			send("", m{"candidates": []m{{"content": m{"role": "model", "parts": []m{{"text": p}}}}}})
		default:
			send("", m{"choices": []m{{"delta": m{"content": p}}}})
		}
	}
	switch which {
	case "claude":
		send("message_delta", m{"type": "message_delta", "delta": m{"stop_reason": map[bool]string{true: "max_tokens", false: "end_turn"}[mode == "cut"]}})
		send("message_stop", m{"type": "message_stop"})
	case "openai":
		if mode == "cut" {
			send("response.incomplete", m{"type": "response.incomplete", "response": m{"incomplete_details": m{"reason": "max_output_tokens"}}})
		} else {
			send("response.completed", m{"type": "response.completed", "response": m{"error": nil}})
		}
	case "gemini":
		send("", m{"candidates": []m{{"content": m{"parts": []m{}}, "finishReason": map[bool]string{true: "MAX_TOKENS", false: "STOP"}[mode == "cut"]}}})
	default:
		send("", m{"choices": []m{{"delta": m{}, "finish_reason": map[bool]string{true: "length", false: "stop"}[mode == "cut"]}}})
		_, _ = io.WriteString(w, "data: [DONE]\n\n")
	}
}

func (s *studio) aiWait(t *testing.T) string {
	t.Helper()
	for i := 0; i < 600; i++ {
		s.mu.Lock()
		on, e := s.ai.On, s.ai.Err
		s.mu.Unlock()
		if !on {
			return e
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the design never ended")
	return ""
}

func TestAI(t *testing.T) {
	tower, _ := os.ReadFile("testdata/tower.json")
	f := &aiStandIn{text: "Here you go:\n```json\n" + string(tower) + "\n```"}
	srv := httptest.NewServer(f)
	defer srv.Close()
	for _, p := range []string{"claude", "openai", "gemini", "other"} {
		aiBase[p] = srv.URL + "/" + p
		defer delete(aiBase, p)
		a := &app{dir: t.TempDir(), account: &Account{}}
		a.studio = openStudio(a)
		s := a.studio
		s.conf.AI = aiConf{Provider: p, Keys: map[string]string{p: "wrong-secret"}, Models: map[string]string{p: "x"}}
		if _, err := s.conf.AI.listModels(t.Context(), p); err == nil || !strings.Contains(err.Error(), "didn't accept the key") {
			t.Errorf("%s with a wrong key: %v", p, err)
		}
		s.conf.AI.Keys[p] = "good-key"
		l, err := s.conf.AI.listModels(t.Context(), p)
		if err != nil {
			t.Fatal(p, err)
		}
		best := suggest(p, l)
		if want := map[string]string{"claude": "claude-opus-5-6", "openai": "gpt-6.2-astra", "gemini": "gemini-3.5-pro", "other": "gpt-6-mini"}[p]; best != want {
			t.Errorf("%s suggests %s, not %s, from %v", p, best, want, l)
		}
		s.conf.AI.Models[p] = best
		if err := s.design("a wizard's tower", false); err != nil {
			t.Fatal(p, err)
		}
		if e := s.aiWait(t); e != "" {
			t.Fatal(p, e)
		}
		d := s.draft
		if d == nil || d.D.Name != "Wizard's tower" || len(d.D.Parts) < 35 || len(d.M.Swaps) != 1 {
			t.Fatalf("%s: %+v", p, d)
		}
		if p == "claude" {
			if f.heads.Get("anthropic-version") != "2026-10-21" || f.last["max_tokens"] != 64000.0 || !strings.Contains(fmt.Sprint(f.last["system"]), "expert Minecraft builder") {
				t.Errorf("the Claude request is wrong: %v %v", f.heads, f.last["max_tokens"])
			}
			t.Log(d.M.W, d.M.H, d.M.D, d.M.Notes, d.M.Swaps, "guide is", len(aiGuide()), "characters")
		}
		if strings.Contains(f.path, "good-key") {
			t.Errorf("%s: the key is in the address", p)
		}
		st, _ := json.Marshal(s.state())
		if strings.Contains(string(st), "good-key") {
			t.Errorf("%s: the key is sent to the page", p)
		}
		// A change keeps the talk so far.
		_ = s.design("make the roof red", true)
		_ = s.aiWait(t)
		if b, _ := json.Marshal(f.last); !strings.Contains(string(b), "make the roof red") || !strings.Contains(string(b), "purple_terracotta") {
			t.Errorf("%s: the change went without the design", p)
		}
		// An answer that's cut short still gives most of a design.
		f.mode = "cut"
		_ = s.design("a wizard's tower", false)
		if e := s.aiWait(t); e != "" || s.draft == nil || len(s.draft.D.Parts) < 15 || !strings.Contains(s.draft.M.Notes[0], "stopped early") {
			t.Errorf("%s cut short: %q", p, e)
		}
		for m, want := range map[string]string{"quota": "no credit left", "busy": "busy or down"} {
			f.mode = m
			_ = s.design("x", false)
			if e := s.aiWait(t); !strings.Contains(e, want) {
				t.Errorf("%s %s: %q", p, m, e)
			}
		}
		f.mode = ""
		if s.draft == nil {
			t.Errorf("%s: a failed try lost the last design", p)
		}
	}
	delete(aiBase, "other")
	c := aiConf{URL: "http://example.com/v1"}
	if _, err := c.base("other"); err == nil {
		t.Error("a key could be sent without encryption")
	}
}

// TestBadDesigns feeds the reader nonsense, which must never crash or hang it.
func TestBadDesigns(t *testing.T) {
	for _, s := range []string{``, `hello`, `{"parts":[]}`, `{"parts":[{"op":"box"}]}`, `{"parts":[{"op":"box","from":[0,0,0],"to":[1e9,1e9,1e9],"block":"stone"}]}`,
		`{"parts":[{"op":"repeat","count":1e9,"step":[0,0,0],"parts":[{"op":"repeat","count":999,"parts":[{"op":"repeat","count":999,"parts":[{"op":"set","at":[0,1,0],"block":"stone"}]}]}]}]}`,
		`{"parts":[{"op":"sphere","at":[0,0,0],"radius":1e9,"block":"stone"},{"op":"cylinder","at":[5,1,5],"radius":-3,"height":1e9,"block":"stone"}]}`,
		`{"parts":[{"op":"roof","style":"hip","from":[0,5,0],"to":[300,5,2],"block":"nonsense"},{"op":"stairs","at":[0,1,0],"steps":1e9,"block":"stone"}]}`,
		`{"parts":[{"op":"box","from":["a",null,{}],"to":[1,2],"block":7},{"op":17},null,5,{"op":"layers","at":[0,0,0],"key":{"a":3},"layers":[["ab"],7]}]}`,
		`{"parts":[{"op":"terrain","biome":"??","from":[0,0,0],"to":[40,0,40],"keep_flat":[[1],"x",[50,50,2,2]]},{"op":"preset","name":"castle","at":[9999,0,0]}]}`,
		`{"name":"x","parts":[{"op":"path","points":[[0,0,0],[1e8,0,1e8]],"width":1e9}]}`, `{"parts":[{"op":"line","from":[0,0,0],"to":[1e9,1e9,0],"width":1e9,"block":"stone"}]}`} {
		t0 := time.Now()
		if d, err := parseDesign(s); err == nil {
			if m, err := d.Build().finish(); err == nil {
				_ = m.mesh(true)
			}
		}
		if d := time.Since(t0); d > 6*time.Second {
			t.Errorf("took %v: %.90s", d, s)
		}
	}
}

// TestServeAI keeps a stand-in AI open, for trying the app by hand.
func TestServeAI(t *testing.T) {
	if os.Getenv("SERVE_AI") == "" {
		t.Skip()
	}
	b, _ := os.ReadFile("testdata/tower.json")
	_ = http.ListenAndServe(os.Getenv("SERVE_AI"), &aiStandIn{text: string(b), slow: 130 * time.Millisecond})
}
