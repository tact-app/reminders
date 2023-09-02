package assistant

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestProviderProtocolRejectsNativeTools(t *testing.T) {
	const isolated = `{"type":"item.completed","item":{"type":"error","message":"Code Mode is unavailable because code-mode host is disabled. Code mode will fail closed; enable ..."}}`
	const start = `{"type":"turn.started"}`
	const msg = `{"type":"item.completed","item":{"type":"agent_message","text":"{\"answer\":\"Synthetic\",\"action\":\"answer\",\"target_id\":\"\",\"view\":\"\",\"fields\":[]}"}}`
	const done = `{"type":"turn.completed"}`
	for _, events := range [][]string{
		{msg, done}, {start, msg, done}, {isolated, start, `{"type":"item.started","item":{"type":"command_execution"}}`, msg, done},
		{isolated, start, msg}, {isolated, start, `{"type":"item.completed","item":{"type":"mcp_tool_call"}}`, msg, done},
	} {
		if _, err := codexResult(strings.NewReader(strings.Join(events, "\n"))); err == nil {
			t.Fatalf("accepted native events: %v", events)
		}
	}
	if out, err := codexResult(strings.NewReader(strings.Join([]string{isolated, start, msg, done}, "\n"))); err != nil || out.Answer != "Synthetic" {
		t.Fatal(out, err)
	}
	for _, text := range []string{`{"type":"result","subtype":"success","is_error":true}`, `{"type":"result","subtype":"success","permission_denials":[{}]}`, `{"type":"result","subtype":"success","structured_output":{"action":"answer","fields":[],"write_to":"/tmp"}}`} {
		if _, err := claudeResult(strings.NewReader(text)); err == nil {
			t.Fatal("accepted unsafe or failed Claude result")
		}
	}
}
func TestNativeUnavailableAndEnvironment(t *testing.T) {
	n := native{locate: func(string) (string, error) { return "", exec.ErrNotFound }}
	if _, err := n.generate(context.Background(), "codex", turn{}); !errors.Is(err, ErrUnavailable) {
		t.Fatal(err)
	}
	for _, p := range n.providers() {
		if p.Installed {
			t.Fatal(p)
		}
	}
	t.Setenv("REMINDERS_VAULT", "private vault path")
	t.Setenv("GITHUB_TOKEN", "fixture token")
	t.Setenv("ANTHROPIC_API_KEY", "fixture Claude credential")
	env := providerEnv("codex")
	for _, name := range []string{"REMINDERS_VAULT", "GITHUB_TOKEN", "ANTHROPIC_API_KEY"} {
		if slices.Contains(env, name+"="+os.Getenv(name)) {
			t.Fatalf("unexpected %s", name)
		}
	}
}

func TestAccountAndRuntimeAvailability(t *testing.T) {
	if _, err := claudeResult(strings.NewReader(`{"type":"result","is_error":true,"result":"Not logged in · Please run /login"}`)); !errors.Is(err, errSignIn) {
		t.Fatal(err)
	}
	if _, err := codexResult(strings.NewReader(`{"type":"turn.failed","error":{"message":"401 Unauthorized"}}`)); !errors.Is(err, errSignIn) {
		t.Fatal(err)
	}
	if _, err := codexResult(strings.NewReader(`{"type":"turn.started"}`)); !errors.Is(err, errCapability) {
		t.Fatal(err)
	}
}

func TestClaudeRequiresAFormattingOnlyRuntime(t *testing.T) {
	good := `{"type":"system","subtype":"init","tools":["StructuredOutput"],"mcp_servers":[]}`
	result := `{"type":"result","subtype":"success","structured_output":{"answer":"Here","action":"answer","fields":[]}}`
	for _, stream := range []string{
		strings.Replace(good, "StructuredOutput", "Bash", 1) + "\n" + result,
		strings.Replace(good, `"mcp_servers":[]`, `"mcp_servers":[{}]`, 1) + "\n" + result,
		good + "\n" + `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read"}]}}` + "\n" + result,
		result,
	} {
		if _, err := claudeStream(strings.NewReader(stream)); err == nil {
			t.Fatal("unverified Claude runtime")
		}
	}
	if _, err := claudeStream(strings.NewReader(good + "\n" + result)); err != nil {
		t.Fatal(err)
	}
}
