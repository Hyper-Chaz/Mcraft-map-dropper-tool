package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// The AI designer. It gives whichever AI the player has a key for the building know-how and the toolkit's language, then
// builds what comes back. Keys stay in the app's own folder and only ever go to the service they belong to.

type aiConf struct {
	Provider string            `json:"provider"`
	Keys     map[string]string `json:"keys"`
	Models   map[string]string `json:"models"`
	URL      string            `json:"url"` // for other services that speak OpenAI's language
}

type aiJob struct {
	On     bool
	Stop   context.CancelFunc
	Chars  int
	Parts  int
	Start  time.Time
	Err    string
	Think  bool
	Ver    int
	Prompt string
}

type draft struct {
	D       *Design
	M       *Model
	Asks    []string // what the player asked for, in order
	Entry   string   // library entry it's saved as
	Partial bool
}

type aiService struct {
	ID, Name, Keys string
	base           string
}

var aiServices = []aiService{
	{"claude", "Claude", "https://platform.claude.com/settings/keys", "https://api.anthropic.com/v1"},
	{"openai", "ChatGPT", "https://platform.openai.com/api-keys", "https://api.openai.com/v1"},
	{"gemini", "Gemini", "https://aistudio.google.com/apikey", "https://generativelanguage.googleapis.com/v1beta"},
	{"other", "Another service", "", ""},
}

type turn struct{ Role, Text string }

// aiBase lets tests point the services at a stand-in.
var aiBase = map[string]string{}

func (c aiConf) base(p string) (string, error) {
	if b := aiBase[p]; b != "" {
		return b, nil
	}
	for _, s := range aiServices {
		if s.ID == p && s.base != "" {
			return s.base, nil
		}
	}
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(c.URL), "/"))
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return "", errors.New("Enter the service's web address first, such as https://openrouter.ai/api/v1.")
	}
	if ip := net.ParseIP(u.Hostname()); u.Scheme == "http" && (ip == nil || !(ip.IsPrivate() || ip.IsLoopback())) {
		return "", errors.New("That address needs to start with https, or your key could be read on the way.")
	}
	return u.String(), nil
}

func (c aiConf) request(ctx context.Context, method, p, path string, body any) (*http.Request, error) {
	base, err := c.base(p)
	if err != nil {
		return nil, err
	}
	var r io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(b)
	}
	q, err := http.NewRequestWithContext(ctx, method, base+path, r)
	if err != nil {
		return nil, err
	}
	q.Header.Set("Content-Type", "application/json")
	k := c.Keys[p]
	switch p {
	case "claude":
		q.Header.Set("x-api-key", k)
		q.Header.Set("anthropic-version", claudeVersion)
	case "gemini":
		q.Header.Set("x-goog-api-key", k)
	default:
		if k != "" {
			q.Header.Set("Authorization", "Bearer "+k)
		}
	}
	return q, nil
}

// aiHTTP never follows a redirect, so a key can't be carried to another site.
var aiHTTP = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func aiName(p string) string {
	for _, s := range aiServices {
		if s.ID == p && p != "other" {
			return s.Name
		}
	}
	return "The AI service"
}

// aiFault puts a service's error into plain words.
func aiFault(p string, code int, body []byte) error {
	var e struct {
		Error json.RawMessage `json:"error"`
	}
	msg := ""
	if json.Unmarshal(body, &e) == nil && len(e.Error) > 0 {
		var o struct{ Message, Type, Status string }
		if json.Unmarshal(e.Error, &o) == nil && o.Message != "" {
			msg = o.Message
		} else {
			_ = json.Unmarshal(e.Error, &msg)
		}
	}
	if msg == "" && len(body) > 0 {
		msg = strings.TrimSpace(string(body[:min(len(body), 300)]))
	}
	n, low := aiName(p), strings.ToLower(msg)
	switch {
	case code == 401 || code == 403 || strings.Contains(low, "api key not valid") || strings.Contains(low, "invalid x-api-key"):
		return fmt.Errorf("%s didn't accept the key. Check you copied all of it, then enter it again in AI settings.\n%s", n, msg)
	case code == 402 || strings.Contains(low, "credit balance") || strings.Contains(low, "insufficient_quota") || strings.Contains(low, "exceeded your current quota") || strings.Contains(low, "billing"):
		return fmt.Errorf("Your %s API account has no credit left. API use is billed separately from a chat subscription. You can also use Copy the prompt, which is free.\n%s", n, msg)
	case code == 429:
		return fmt.Errorf("%s says you've sent too much for now. Wait a minute and try again.\n%s", n, msg)
	case code == 404:
		return fmt.Errorf("%s doesn't offer that model to your key. Pick another one in AI settings.\n%s", n, msg)
	case code >= 500 || strings.Contains(low, "overloaded"):
		return fmt.Errorf("%s is busy or down right now. Try again shortly.\n%s", n, msg)
	}
	return fmt.Errorf("%s couldn't do that.\n%s", n, msg)
}

type aiModel struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	max  int
	line string
}

// listModels asks the service what the key can use, newest first, so the app never goes stale.
func (c aiConf) listModels(ctx context.Context, p string) ([]aiModel, error) {
	path := "/models"
	switch p {
	case "claude":
		path += "?limit=100"
	case "gemini":
		path += "?pageSize=200"
	}
	q, err := c.request(ctx, "GET", p, path, nil)
	if err != nil {
		return nil, err
	}
	r, err := aiHTTP.Do(q)
	if err != nil {
		return nil, aiOffline(p, err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if r.StatusCode != 200 {
		return nil, aiFault(p, r.StatusCode, b)
	}
	var l struct {
		Data []struct {
			ID      string `json:"id"`
			Display string `json:"display_name"`
			Name    string `json:"name"`
			Line    string `json:"line"`
			Max     int    `json:"max_tokens"`
			Created any    `json:"created"`
			At      string `json:"created_at"`
		} `json:"data"`
		Models []struct {
			Name    string   `json:"name"`
			Display string   `json:"displayName"`
			Max     int      `json:"outputTokenLimit"`
			Can     []string `json:"supportedGenerationMethods"`
		} `json:"models"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("%s sent a list of models that can't be read.", aiName(p))
	}
	var out []aiModel
	if p == "gemini" {
		for _, m := range l.Models {
			id := strings.TrimPrefix(m.Name, "models/")
			if !strings.HasPrefix(id, "gemini-") || !strings.Contains(strings.Join(m.Can, " "), "generateContent") || hasAny(id, "image", "tts", "audio", "live", "embedding", "robotics", "computer-use") {
				continue
			}
			out = append(out, aiModel{ID: id, Name: m.Display, max: m.Max})
		}
		sort.SliceStable(out, func(i, j int) bool { return natural(out[i].ID) > natural(out[j].ID) })
		return out, nil
	}
	when := map[string]float64{}
	for _, m := range l.Data {
		if p == "openai" && (!(strings.HasPrefix(m.ID, "gpt-") || len(m.ID) > 1 && m.ID[0] == 'o' && m.ID[1] >= '0' && m.ID[1] <= '9') || hasAny(m.ID, "audio", "realtime", "image", "tts", "transcribe", "embedding", "moderation", "search", "instruct", "live", "translate")) {
			continue
		}
		n := m.Display
		if n == "" {
			n = m.Name
		}
		if n == "" {
			n = m.ID
		}
		if f, ok := m.Created.(float64); ok {
			when[m.ID] = f
		} else if t, err := time.Parse(time.RFC3339, m.At); err == nil {
			when[m.ID] = float64(t.Unix())
		}
		out = append(out, aiModel{ID: m.ID, Name: n, max: m.Max, line: m.Line})
	}
	if p != "other" {
		sort.SliceStable(out, func(i, j int) bool { return when[out[i].ID] > when[out[j].ID] })
	}
	return out, nil
}

func hasAny(s string, l ...string) bool {
	for _, x := range l {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

// natural pads numbers so that 3.10 sorts after 3.9.
func natural(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		j := i
		for j < len(s) && s[j] >= '0' && s[j] <= '9' {
			j++
		}
		if j > i {
			fmt.Fprintf(&b, "%08s", s[i:j])
			i = j
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// suggest picks a sensible model to start with: capable, but not the priciest.
func suggest(p string, l []aiModel) string {
	pick := func(ok func(aiModel) bool) string {
		for _, m := range l {
			if ok(m) {
				return m.ID
			}
		}
		return ""
	}
	id := ""
	switch p {
	case "claude":
		id = pick(func(m aiModel) bool { return m.line == "opus" || strings.Contains(m.ID, "opus") })
	case "openai":
		id = pick(func(m aiModel) bool {
			return strings.HasPrefix(m.ID, "gpt-") && !hasAny(m.ID, "mini", "nano", "codex", "chat", "pro")
		})
	case "gemini":
		id = pick(func(m aiModel) bool { return strings.Contains(m.ID, "pro") && !hasAny(m.ID, "exp", "preview") })
		if id == "" {
			id = pick(func(m aiModel) bool { return strings.Contains(m.ID, "flash") && !strings.Contains(m.ID, "lite") })
		}
	}
	if id == "" && len(l) > 0 {
		id = l[0].ID
	}
	return id
}

func aiOffline(p string, err error) error {
	if errors.Is(err, context.Canceled) {
		return err
	}
	return fmt.Errorf("Couldn't reach %s. Check the phone is online.\n%v", aiName(p), err)
}

// stream sends the conversation and calls got with each piece of the answer. It reports whether the answer was cut short.
func (c aiConf) stream(ctx context.Context, p, model string, maxOut int, system string, talk []turn, got func(string), thinking func()) (cut bool, err error) {
	if maxOut <= 0 {
		maxOut = 32000
	}
	maxOut = min(maxOut, 64000)
	msgs := func(ai string) (l []map[string]any) {
		for _, t := range talk {
			r := t.Role
			if r == "ai" {
				r = ai
			}
			l = append(l, map[string]any{"role": r, "content": t.Text})
		}
		return
	}
	var path string
	var body map[string]any
	switch p {
	case "claude":
		path, body = "/messages", map[string]any{"model": model, "max_tokens": maxOut, "system": system, "messages": msgs("assistant"), "stream": true}
	case "openai":
		path, body = "/responses", map[string]any{"model": model, "instructions": system, "input": msgs("assistant"), "stream": true, "store": false}
	case "gemini":
		var l []map[string]any
		for _, t := range talk {
			r := "user"
			if t.Role == "ai" {
				r = "model"
			}
			l = append(l, map[string]any{"role": r, "parts": []map[string]any{{"text": t.Text}}})
		}
		path = "/models/" + url.PathEscape(model) + ":streamGenerateContent?alt=sse"
		body = map[string]any{"systemInstruction": map[string]any{"parts": []map[string]any{{"text": system}}}, "contents": l, "generationConfig": map[string]any{"maxOutputTokens": maxOut}}
	default:
		path, body = "/chat/completions", map[string]any{"model": model, "messages": append([]map[string]any{{"role": "system", "content": system}}, msgs("assistant")...), "stream": true}
	}
	q, err := c.request(ctx, "POST", p, path, body)
	if err != nil {
		return false, err
	}
	r, err := aiHTTP.Do(q)
	if err != nil {
		return false, aiOffline(p, err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		return false, aiFault(p, r.StatusCode, b)
	}
	s := bufio.NewScanner(r.Body)
	s.Buffer(make([]byte, 1<<16), 16<<20)
	ended := false
	for s.Scan() {
		line, ok := strings.CutPrefix(s.Text(), "data:")
		if !ok {
			continue
		}
		line = strings.TrimSpace(line)
		if line == "[DONE]" {
			ended = true
			break
		}
		var e struct {
			Type  string          `json:"type"`
			Error json.RawMessage `json:"error"`
			Delta json.RawMessage `json:"delta"`
			// OpenAI
			Message  string `json:"message"`
			Response struct {
				Error      *struct{ Message string } `json:"error"`
				Incomplete *struct{ Reason string }  `json:"incomplete_details"`
			} `json:"response"`
			// Gemini
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text    string `json:"text"`
						Thought bool   `json:"thought"`
					} `json:"parts"`
				} `json:"content"`
				Finish string `json:"finishReason"`
			} `json:"candidates"`
			Feedback *struct {
				Block string `json:"blockReason"`
			} `json:"promptFeedback"`
			// chat completions
			Choices []struct {
				Delta struct {
					Content   string `json:"content"`
					Reasoning string `json:"reasoning"`
				} `json:"delta"`
				Finish string `json:"finish_reason"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(line), &e) != nil {
			continue
		}
		if len(e.Error) > 0 && string(e.Error) != "null" {
			return cut, aiFault(p, 0, []byte(line))
		}
		switch e.Type {
		case "content_block_delta":
			var d struct{ Type, Text string }
			_ = json.Unmarshal(e.Delta, &d)
			if d.Type == "text_delta" {
				got(d.Text)
			} else {
				thinking()
			}
		case "message_delta":
			var d struct {
				Stop string `json:"stop_reason"`
			}
			_ = json.Unmarshal(e.Delta, &d)
			if d.Stop == "max_tokens" {
				cut = true
			}
			if d.Stop == "refusal" {
				return cut, fmt.Errorf("%s declined to design that. Try describing it differently.", aiName(p))
			}
		case "message_stop", "response.completed":
			ended = true
		case "response.output_text.delta":
			var d string
			_ = json.Unmarshal(e.Delta, &d)
			got(d)
		case "response.incomplete":
			cut, ended = true, true
		case "response.failed":
			m := "it stopped without saying why"
			if e.Response.Error != nil {
				m = e.Response.Error.Message
			}
			b, _ := json.Marshal(map[string]any{"error": map[string]any{"message": m}})
			return cut, aiFault(p, 0, b)
		case "message_start", "content_block_start", "response.created", "response.in_progress":
			thinking()
		}
		for _, x := range e.Candidates {
			for _, t := range x.Content.Parts {
				if t.Thought {
					thinking()
				} else {
					got(t.Text)
				}
			}
			switch x.Finish {
			case "":
			case "STOP":
				ended = true
			case "MAX_TOKENS":
				cut, ended = true, true
			default:
				return cut, fmt.Errorf("Gemini stopped early (%s). Try describing it differently.", strings.ToLower(x.Finish))
			}
		}
		if e.Feedback != nil && e.Feedback.Block != "" {
			return cut, fmt.Errorf("Gemini declined to design that (%s). Try describing it differently.", strings.ToLower(e.Feedback.Block))
		}
		for _, x := range e.Choices {
			if x.Delta.Content != "" {
				got(x.Delta.Content)
			} else if x.Delta.Reasoning != "" {
				thinking()
			}
			if x.Finish == "length" {
				cut = true
			}
			if x.Finish != "" {
				ended = true
			}
		}
	}
	if err := s.Err(); err != nil {
		return true, aiOffline(p, err)
	}
	return cut || !ended, nil
}

// design runs a request in the background. refine keeps the current draft and asks for changes to it.
func (s *studio) design(ask string, refine bool) error {
	ask = strings.TrimSpace(ask)
	if ask == "" {
		return errors.New("Describe what you'd like first.")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.conf.AI
	p := c.Provider
	switch {
	case s.ai.On:
		return errors.New("It's still working on the last design.")
	case p == "":
		return errors.New("Choose an AI service in AI settings first, or use Copy the prompt.")
	case c.Keys[p] == "" && p != "other":
		return fmt.Errorf("Add your %s key in AI settings first, or use Copy the prompt.", aiName(p))
	case c.Models[p] == "":
		return errors.New("Choose a model in AI settings first.")
	}
	talk, asks := s.talk(ask, refine)
	old := s.draft
	ctx, stop := context.WithTimeout(context.Background(), 25*time.Minute)
	s.ai = aiJob{On: true, Stop: stop, Start: time.Now(), Prompt: ask, Ver: s.ai.Ver + 1}
	go func() {
		defer stop()
		var text strings.Builder
		var shown time.Time
		wait := 1500 * time.Millisecond // between pictures, longer when the design is slow to draw
		maxOut := 0
		lctx, lstop := context.WithTimeout(ctx, 20*time.Second)
		if l, err := c.listModels(lctx, p); err == nil {
			for _, m := range l {
				if m.ID == c.Models[p] {
					maxOut = m.max
				}
			}
		}
		lstop()
		cut, err := c.stream(ctx, p, c.Models[p], maxOut, aiGuide(), talk, func(t string) {
			text.WriteString(t)
			s.mu.Lock()
			s.ai.Chars, s.ai.Think = text.Len(), false
			s.mu.Unlock()
			if time.Since(shown) < wait {
				return
			}
			shown = time.Now()
			if d, e := parseDesign(text.String()); e == nil { // show it going up as it's written
				if m, e := d.Build().finish(); e == nil {
					s.mu.Lock()
					if len(d.Parts) != s.ai.Parts {
						s.ai.Parts = len(d.Parts)
						s.draft = &draft{D: d, M: m, Asks: asks, Partial: true}
						s.ai.Ver++
					}
					s.mu.Unlock()
				}
			}
			wait = max(wait, 5*time.Since(shown))
			shown = time.Now()
		}, func() {
			s.mu.Lock()
			s.ai.Think = text.Len() == 0
			s.mu.Unlock()
		})
		var d *Design
		var m *Model
		stopped := errors.Is(err, context.Canceled)
		if err == nil || stopped || text.Len() > 0 {
			var e error
			if d, e = parseDesign(text.String()); e == nil {
				m, e = d.Build().finish()
			}
			if e != nil && err == nil {
				err = fmt.Errorf("%s answered, but not with a design MapDrop can build. Try again, or word it differently.\n%v", aiName(p), e)
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.ai.On = false
		s.ai.Ver++
		if m == nil {
			s.draft = old
		} else {
			if cut || err != nil {
				m.Notes = append([]string{"the answer stopped early, so the design may be missing its last parts"}, m.Notes...)
			}
			e := ""
			if refine && old != nil {
				e = old.Entry
			}
			s.draft = &draft{D: d, M: m, Asks: asks, Entry: e}
			s.keepDraft()
		}
		if err != nil && !stopped {
			s.ai.Err = err.Error()
		}
	}()
	return nil
}

func (s *studio) talk(ask string, refine bool) ([]turn, []string) {
	if refine && s.draft != nil && s.draft.D != nil {
		b, _ := json.Marshal(s.draft.D)
		first := "Design this: " + strings.Join(s.draft.Asks, ". Then: ")
		return []turn{{"user", first}, {"ai", string(b)}, {"user", "Change the design like this: " + ask + "\nReply with the whole design again as JSON, keeping everything I didn't mention."}}, append(append([]string{}, s.draft.Asks...), ask)
	}
	return []turn{{"user", "Design this: " + ask}}, []string{ask}
}

type savedDraft struct {
	D     *Design
	Asks  []string
	Entry string
}

func (s *studio) keepDraft() {
	if d := s.draft; d != nil && d.D != nil {
		_ = writeJSON(filepath.Join(s.dir, "draft.json"), savedDraft{d.D, d.Asks, d.Entry})
	}
}

func (s *studio) loadDraft() {
	b, err := os.ReadFile(filepath.Join(s.dir, "draft.json"))
	var d savedDraft
	if err != nil || json.Unmarshal(b, &d) != nil || d.D == nil {
		return
	}
	if m, err := d.D.Build().finish(); err == nil {
		s.mu.Lock()
		if s.draft == nil && !s.ai.On {
			s.draft = &draft{D: d.D, M: m, Asks: d.Asks, Entry: d.Entry}
			s.ai.Ver++
		}
		s.mu.Unlock()
	}
}

// aiGuide is everything the AI needs to know. The lists come from the code, so they're always right.
var aiGuide = sync.OnceValue(func() string {
	var ps, bs strings.Builder
	for _, p := range presets {
		fmt.Fprintf(&ps, "- %s: %s. Styles: %s. Sizes 0-%d", p.ID, p.About, strings.Join(p.Styles, ", "), len(p.Sizes)-1)
		if len(p.Sizes) > 1 && p.Sizes[0] != "Small" {
			fmt.Fprintf(&ps, " (%s)", strings.Join(p.Sizes, ", "))
		}
		if m, err := makeSource(Source{Kind: "preset", ID: p.ID, V: p.V}); err == nil {
			fmt.Fprintf(&ps, ", smallest is %d wide (X) by %d deep (Z) by %d high", m.W, m.D, m.H)
		}
		ps.WriteString(".\n")
	}
	for _, b := range biomes {
		fmt.Fprintf(&bs, "%s, ", b.ID)
	}
	return strings.NewReplacer("{{PRESETS}}", ps.String(), "{{BIOMES}}", strings.TrimSuffix(bs.String(), ", ")).Replace(guideText)
})
