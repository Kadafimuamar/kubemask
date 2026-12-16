package provider

import (
	"os"
	"strings"
	"testing"

	"github.com/wonderg/kubemask/pkg/kubemask"
)

func TestVerifiedPrompts(t *testing.T) {
	b, err := os.ReadFile("../../examples/input.yaml")
	if err != nil {
		t.Fatal(err)
	}
	x, err := kubemask.Reproduce(strings.NewReader(string(b)), kubemask.Options{})
	if err != nil {
		t.Fatal(err)
	}
	full, err := BuildPrompt(x, false)
	if err != nil || !strings.Contains(full.Text(), x.Mismatch) || !strings.Contains(full.Text(), x.Control) {
		t.Fatal(err)
	}
	short, err := BuildPrompt(x, true)
	if err != nil || Estimate(short.Text()) >= Estimate(full.Text()) || len(short.Text()) >= len(full.Text()) || !strings.Contains(short.Stats(), "saved") {
		t.Fatal(err)
	}
	for _, name := range []string{"codex", "claude"} {
		req, err := short.Prepare(name, "")
		if err != nil || string(req.body) != short.Text() {
			t.Fatal(err)
		}
	}
	x.Control = x.Mismatch
	if _, err := BuildPrompt(x, true); err == nil {
		t.Fatal("corrupt control accepted")
	}
}

func TestCounterPrivacy(t *testing.T) {
	for _, tc := range []struct{ name, data, want string }{
		{"openai", `{"usage":{"input_tokens":0,"output_tokens":5,"total_tokens":5}}`, "input=0 output=5 total=5"},
		{"anthropic", `{"usage":{"input_tokens":10,"output_tokens":3,"cache_read_input_tokens":9,"cache_creation_input_tokens":2}}`, "input=10 output=3 cache_read=9 cache_creation=2"},
		{"gemini", `{"usageMetadata":{"promptTokenCount":19,"candidatesTokenCount":11,"totalTokenCount":34,"thoughtsTokenCount":4}}`, "input=19 output=11 total=34 thoughts=4"},
		{"ollama", `{"prompt_eval_count":17,"eval_count":2}`, "input=17 output=2"},
		{"openai", `{"usage":{"input_tokens":"private-marker"}}`, "unavailable"},
		{"openai", `{"usage":{"input_tokens":-1}}`, "unavailable"},
		{"gemini", "{}", "unavailable"},
	} {
		if got := counters(tc.name, []byte(tc.data)).String(); got != tc.want {
			t.Fatal(tc.name, got)
		}
	}
}

func TestMeteredClientErrors(t *testing.T) {
	for _, tc := range []struct{ name, reply string }{
		{"codex", `{"type":"item.completed","item":{"type":"agent_message","text":"private-marker"}}`},
		{"codex", `{"type":"error","message":"private-marker"}`},
		{"codex", "private-marker"},
		{"claude", `{"type":"result","is_error":true,"result":"private-marker"}`},
		{"claude", `{"type":"unexpected","result":"private-marker"}`},
	} {
		out, err := clientReply(tc.name, tc.reply, &Usage{})
		if err == nil || out != "" || strings.Contains(err.Error(), "private") {
			t.Fatal(out, err)
		}
	}
}
