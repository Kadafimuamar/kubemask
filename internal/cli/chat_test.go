package cli

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestManualChat(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	env := environment{getenv: func(string) string { t.Fatal("credential lookup"); return "" }, transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("network"); return nil, nil })}
	prompt, stats, err := execute(env, "", "chat", sample, "--usage")
	if err != nil || !strings.Contains(prompt, "kind: Service") || !strings.Contains(stats, "estimated") || strings.Contains(prompt, "estimated") {
		t.Fatal(err, prompt, stats)
	}
	checkPrivate(t, prompt+stats)
	session := filepath.Join(dir, "local.key")
	file := filepath.Join(dir, "prompt.txt")
	out, stats, err := execute(env, "", "chat", sample, "--compact", "--usage", "--out", file, "--session", session)
	if err != nil || out != "" || !strings.Contains(stats, "saved") {
		t.Fatal(err, out, stats)
	}
	for _, path := range []string{session, file} {
		f, err := os.Stat(path)
		if err != nil || f.Mode().Perm() != 0600 {
			t.Fatal(err, f)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		checkPrivate(t, string(b))
	}
	b, _ := os.ReadFile(file)
	if len(b) >= len(prompt) || strings.Contains(string(b), "estimated") {
		t.Fatal(string(b))
	}
	if _, _, err := execute(env, "", "chat", sample, "--out", file); err == nil {
		t.Fatal("overwritten prompt")
	}
	if _, _, err := execute(env, "", "chat", sample, "--session", session); err == nil {
		t.Fatal("overwritten session")
	}
	alias := regexp.MustCompile("service-[a-f0-9]+").FindString(string(b))
	reply := "\x1b" + alias + "! " + alias + "-extra\u202e"
	out, diag, err := execute(env, reply, "decode", sample, "--session", session)
	if err != nil || diag != "" || out != "payments-api! "+alias+"-extra\n" {
		t.Fatal(err, out, diag)
	}
	answer := filepath.Join(dir, "answer")
	if err := os.WriteFile(answer, []byte(reply), 0600); err != nil {
		t.Fatal(err)
	}
	out, _, err = execute(env, "", "decode", sample, "--session", session, "--reply", answer)
	if err != nil || !strings.Contains(out, "payments-api!") {
		t.Fatal(err, out)
	}
	for _, args := range [][]string{{"decode", "../../examples/list.yaml", "--session", session}, {"decode", sample, "--session", file}, {"decode", sample, "--session", session, "--include-missing"}, {"decode", sample, "--session", session, "--reply", file}, {"chat", sample, "--send"}, {"decode", "-", "--session", session}} {
		if out, _, err := execute(env, reply, args...); err == nil || out != "" {
			t.Fatal(args, err, out)
		}
	}
	if out, _, err := execute(env, strings.Repeat("x", 1<<20+1), "decode", sample, "--session", session); err == nil || out != "" {
		t.Fatal("oversized reply accepted")
	}
}

func TestPromptBudget(t *testing.T) {
	env := environment{getenv: func(string) string { t.Fatal("credentials"); return "" }, transport: roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("network"); return nil, nil })}
	for _, name := range []string{"claude", "codex", "openai", "anthropic", "gemini", "ollama"} {
		args := []string{"ask", sample, "--provider", name, "--model", "example", "--usage", "--compact"}
		out, stats, err := execute(env, "", args...)
		if err != nil || !strings.Contains(stats, "saved") || !strings.Contains(out, "service-") || strings.Contains(out, "kind: Service") {
			t.Fatal(name, err, out, stats)
		}
		checkPrivate(t, out+stats)
		out, _, err = execute(env, "", append(args, "--send", "--yes", "--max-input-tokens", "1")...)
		if err == nil || out != "" || !strings.Contains(err.Error(), "budget") {
			t.Fatal(name, err, out)
		}
	}
	if out, _, err := execute(env, "", "chat", sample, "--max-input-tokens", "1"); err == nil || out != "" {
		t.Fatal("budget not enforced")
	}
}

func TestReportedUsage(t *testing.T) {
	for _, tc := range []struct{ name, reply, want string }{
		{"openai", `{"output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":11,"output_tokens":5,"total_tokens":16}}`, "input=11 output=5 total=16"},
		{"anthropic", `{"content":[{"type":"text","text":"ok"}],"usage":{"input_tokens":11,"output_tokens":5,"cache_read_input_tokens":4,"cache_creation_input_tokens":2}}`, "input=11 output=5 cache_read=4 cache_creation=2"},
		{"gemini", `{"candidates":[{"content":{"parts":[{"text":"ok"}]}}],"usageMetadata":{"promptTokenCount":11,"candidatesTokenCount":5,"totalTokenCount":19,"thoughtsTokenCount":3}}`, "input=11 output=5 total=19 thoughts=3"},
		{"ollama", `{"message":{"content":"ok"},"prompt_eval_count":11,"eval_count":0}`, "input=11 output=0"},
		{"ollama", `{"message":{"content":"ok"}}`, "unavailable"},
	} {
		env := environment{getenv: func(string) string { return "test-secret" }, transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(r.Body)
			checkPrivate(t, string(b))
			if strings.Contains(string(b), "kind: Service") || !strings.Contains(string(b), "service-") {
				t.Fatal("wrong payload")
			}
			return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(tc.reply))}, nil
		})}
		out, stats, err := execute(env, "", "ask", sample, "--masked", "--send", "--yes", "--provider", tc.name, "--model", "example", "--compact", "--usage")
		if err != nil || !strings.Contains(stats, tc.want) || !strings.Contains(out, "ok") {
			t.Fatal(fmt.Sprint(tc.name, err, out, stats))
		}
		checkPrivate(t, stats+out)
	}
}

func TestCLIUsage(t *testing.T) {
	for _, name := range []string{"claude", "codex"} {
		dir := t.TempDir()
		t.Setenv("PATH", dir)
		stub := `#!/bin/sh
/bin/cat >/dev/null
case "$*" in
 *--json*) echo '{"type":"item.completed","item":{"type":"agent_message","text":"confirmed"}}'
 echo '{"type":"turn.completed","usage":{"input_tokens":84,"output_tokens":5,"cached_input_tokens":3}}';;
 *"--output-format json"*) echo '{"type":"result","is_error":false,"result":"confirmed","usage":{"input_tokens":84,"output_tokens":5},"session_id":"private-info"}';;
 *) exit 5;;
esac`
		if err := os.WriteFile(filepath.Join(dir, name), []byte(stub), 0700); err != nil {
			t.Fatal(err)
		}
		out, stats, err := execute(environment{}, "", "ask", sample, "--provider", name, "--send", "--yes", "--usage", "--compact", "--masked")
		if err != nil || !strings.Contains(stats, "input=84 output=5") || !strings.Contains(out, "confirmed") || strings.Contains(out+stats, "private-info") {
			t.Fatal(name, err, stats, out)
		}
	}
}

func TestManualChatControls(t *testing.T) {
	d := t.TempDir()
	key := filepath.Join(d, "session")
	src := "../../examples/list.yaml"
	flags := []string{"--include-missing", "--pod", "lab/batch"}
	out, _, err := execute(environment{}, "", append([]string{"chat", src, "--compact", "--session", key}, flags...)...)
	if err != nil || !strings.Contains(out, "null") {
		t.Fatal(err, out)
	}
	id := regexp.MustCompile("pod-[a-f0-9]+").FindString(out)
	args := append([]string{"decode", src, "--session", key}, flags...)
	if v, _, err := execute(environment{}, id, args...); err != nil || v != "batch\n" {
		t.Fatal(v, err)
	}
	for _, bad := range []string{"", "a foreign alias pod-abcdef", "\x1b", out} {
		if v, _, err := execute(environment{}, bad, args...); err == nil || v != "" {
			t.Fatal("invalid reply accepted")
		}
	}
	if err := os.Chmod(key, 0644); err != nil {
		t.Fatal(err)
	}
	if v, _, err := execute(environment{}, id, args...); err == nil || v != "" {
		t.Fatal("insecure key accepted")
	}
	for _, args := range [][]string{{"chat", sample, "--max-input-tokens", "-1"}, {"chat", sample, "--session", "-"}, {"ask", sample, "--compact"}, {"chat", sample, "--out", key, "--session", key}, {"decode", sample}, {"chat", sample, "--max-changes", "0"}} {
		if v, _, err := execute(environment{}, "", args...); err == nil || v != "" {
			t.Fatal(args)
		}
	}
}

func TestManualReplyUsage(t *testing.T) {
	key := filepath.Join(t.TempDir(), "session")
	p, _, err := execute(environment{}, "", "chat", sample, "--session", key)
	if err != nil {
		t.Fatal(err)
	}
	id := regexp.MustCompile("service-[a-f0-9]+").FindString(p)
	out, stats, err := execute(environment{}, id, "decode", sample, "--session", key, "--usage")
	if err != nil || out != "payments-api\n" || !strings.Contains(stats, "estimated output=") || strings.Contains(stats, id) {
		t.Fatal(err, out, stats)
	}
	checkPrivate(t, stats)
}
