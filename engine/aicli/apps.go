// Package aicli asks the AI apps the user already pays for, through their own command-line tools,
// signed in with the user's subscriptions or their free tiers. Money 24 pays for no AI.
//
// Each app gets the question with no tools, no saved session and an empty working folder, and must
// answer in a fixed JSON shape. A web ask adds web search and page reading, on the apps that can,
// and nothing else. Answers are untrusted input: nothing here places a trade.
// The apps run on the machine that runs the desk, as the signed-in Windows user, because that is
// where they are signed in.
package aicli

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

const (
	APP_CLAUDE   = "claude"
	APP_CODEX    = "codex"
	APP_GEMINI   = "gemini"
	APP_OPENCODE = "opencode"

	// Fast models at low effort: news decays in seconds. Each can be changed in .env without a rebuild.
	CLAUDE_MODEL   = "haiku"
	CLAUDE_EFFORT  = "low"
	CODEX_EFFORT   = "low"
	GEMINI_MODEL   = "gemini-3.8-flash-low"
	OPENCODE_MODEL = "opencode/deepseek-v4.1-flash-free"
	// OpenCode serves free models from several labs, and each is a second opinion of its own: a
	// machine with no subscription signed in still has more than one AI to agree. Each model here is
	// asked as its own app. M24D_AI_OPENCODE_MORE replaces the list; "off" asks only the first model.
	OPENCODE_MORE        = "opencode/hy4-flash-free,opencode/iceman-free"
	OPENCODE_MORE_OFF    = "off"
	OPENCODE_MODEL_PATH  = "opencode/"
	OPENCODE_FREE_SUFFIX = "-free"
	// Deep asks (advice on one play, asked by a person) trade speed for a stronger read.
	CLAUDE_DEEP_MODEL = "sonnet"
	GEMINI_DEEP_MODEL = "gemini-3.8-flash-medium"
	DEEP_EFFORT       = "medium"
	// The only tools a web ask gets: search and read pages. No shell, no files.
	CLAUDE_WEB_TOOLS = "WebSearch,WebFetch"
	CODEX_WEB_LIVE   = `web_search="live"`
	CODEX_WEB_OFF    = `web_search="disabled"`
	ENV_DEEP_SUFFIX  = "_DEEP" // M24D_AI_CLAUDE_MODEL_DEEP and so on: the model for deep asks

	ENV_CLAUDE_MODEL   = "M24D_AI_CLAUDE_MODEL"
	ENV_CODEX_MODEL    = "M24D_AI_CODEX_MODEL"
	ENV_GEMINI_MODEL   = "M24D_AI_GEMINI_MODEL"
	ENV_OPENCODE_MODEL = "M24D_AI_OPENCODE_MODEL"
	ENV_OPENCODE_MORE  = "M24D_AI_OPENCODE_MORE"
	ENV_APPS           = "M24D_AI_APPS" // comma-separated app ids to use; empty uses every one that is installed

	SCHEMA_FILE   = "schema.json"
	ANSWER_FILE   = "answer.json"
	STDIN_PROMPT  = "-"
	PRINT_TIMEOUT = "90s"
	SCHEMA_PROMPT = "\n\nAnswer with one JSON object and nothing else, matching this JSON Schema:\n"
)

// SIGN_IN_HINTS are what each app prints when it is not signed in or is out of usage, lower case.
var SIGN_IN_HINTS = []string{"/login", "not logged in", "log in", "login required", "unauthorized", "sign in", "authenticate"}
var LIMIT_HINTS = []string{"usage limit", "rate limit", "quota", "limit reached", "too many requests"}

// jsonObject finds the last top-level JSON object in free text, for apps that print decoration around it.
var jsonObject = regexp.MustCompile(`(?s)\{.*\}`)
var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

// App is one AI command-line tool and how to ask it a single question.
type App struct {
	ID     string `json:"id"`
	Name   string `json:"name"`    // what the user knows it as
	Via    string `json:"via"`     // the tool that carries the question
	Plan   string `json:"plan"`    // whose plan pays: the user's subscription, or a free tier
	SignIn string `json:"sign_in"` // the one-time step on the desk machine
	Model  string `json:"model"`
	// DeepModel answers deep asks.
	DeepModel string `json:"deep_model"`
	// Web: the app can search the web on a web ask. The others answer from what they know.
	Web   bool `json:"web"`
	bins  []string
	stdin bool // the prompt goes on stdin, so long articles never hit the command-line limit
	// The tool cannot enforce a JSON Schema, so the schema is written into the prompt instead.
	schemaInPrompt bool
	args           func(c call) []string
	parse          func(stdout []byte, answerFile string) (json.RawMessage, error)
	envName        string
}

// call is everything one command line is built from.
type call struct {
	Model, SchemaJSON, SchemaFile, AnswerFile, Prompt string
	Deep, Web                                         bool
}

// effort is the reasoning effort for this ask: the app's quick one, or DEEP_EFFORT.
func (c call) effort(quick string) string {
	if c.Deep {
		return DEEP_EFFORT
	}
	return quick
}

// EXE ends an executable's name on this system: ".exe" on Windows, nothing on Linux and macOS, where an
// app installed for one account lands in ~/.local/bin.
var EXE = map[bool]string{true: ".exe"}[runtime.GOOS == "windows"]

// Apps lists every app in the order they are usually fastest, with models from the environment.
func Apps() []App {
	home, _ := os.UserHomeDir()
	appData := os.Getenv("APPDATA")
	localAppData := os.Getenv("LOCALAPPDATA")
	apps := []App{
		{ID: APP_CLAUDE, Name: "Claude", Via: "Claude Code", Plan: "your Claude plan", SignIn: "run `claude` once and sign in",
			Model: CLAUDE_MODEL, DeepModel: CLAUDE_DEEP_MODEL, Web: true, envName: ENV_CLAUDE_MODEL, stdin: true,
			bins: []string{"claude", filepath.Join(home, ".local", "bin", "claude"+EXE)},
			args: func(c call) []string {
				a := []string{"-p", "--output-format", "json", "--json-schema", c.SchemaJSON, "--tools", ""}
				if c.Web {
					a = []string{"-p", "--output-format", "json", "--json-schema", c.SchemaJSON, "--tools", CLAUDE_WEB_TOOLS, "--allowedTools", CLAUDE_WEB_TOOLS}
				}
				return append(a, "--no-session-persistence", "--strict-mcp-config", "--setting-sources", "",
					"--effort", c.effort(CLAUDE_EFFORT), "--model", c.Model)
			},
			parse: parseClaude},
		{ID: APP_CODEX, Name: "ChatGPT", Via: "Codex", Plan: "your ChatGPT plan", SignIn: "run `codex login` and choose Sign in with ChatGPT",
			Web: true, envName: ENV_CODEX_MODEL, stdin: true,
			bins: []string{"codex", filepath.Join(localAppData, "Programs", "OpenAI", "Codex", "bin", "codex"+EXE), filepath.Join(home, ".local", "bin", "codex"+EXE)},
			args: func(c call) []string {
				web := CODEX_WEB_OFF
				if c.Web {
					web = CODEX_WEB_LIVE
				}
				a := []string{"exec", "--ephemeral", "--skip-git-repo-check", "--ignore-user-config", "-s", "read-only",
					"-c", web, "-c", `model_reasoning_effort="` + c.effort(CODEX_EFFORT) + `"`,
					"--output-schema", c.SchemaFile, "-o", c.AnswerFile}
				if c.Model != "" {
					a = append(a, "-m", c.Model)
				}
				return append(a, STDIN_PROMPT)
			},
			parse: parseAnswerFile},
		{ID: APP_GEMINI, Name: "Gemini", Via: "Antigravity", Plan: "your Google account", SignIn: "open Antigravity once and sign in with Google",
			Model: GEMINI_MODEL, DeepModel: GEMINI_DEEP_MODEL, envName: ENV_GEMINI_MODEL,
			bins: []string{"agy", filepath.Join(localAppData, "agy", "bin", "agy"+EXE)},
			// No web: headless Antigravity searches through a shell command, and the shell stays blocked.
			args: func(c call) []string {
				return []string{"-p", c.Prompt, "--output-format", "json", "--json-schema", c.SchemaJSON, "--model", c.Model,
					"--disable-slash-commands", "--sandbox", "--print-timeout", PRINT_TIMEOUT}
			},
			parse: parseAntigravity},
		{ID: APP_OPENCODE, Name: "OpenCode", Via: "OpenCode", Plan: "OpenCode's free models", SignIn: "nothing: its free models need no account",
			Model: OPENCODE_MODEL, envName: ENV_OPENCODE_MODEL, schemaInPrompt: true,
			bins: []string{filepath.Join(appData, "npm", "node_modules", "opencode-ai", "bin", "opencode"+EXE), "opencode", filepath.Join(home, ".local", "bin", "opencode"+EXE)},
			args: func(c call) []string {
				return []string{"run", "--pure", "--agent", "plan", "-m", c.Model, c.Prompt}
			},
			parse: parseLastObject},
	}
	for i := range apps {
		apps[i].Model = cmp.Or(os.Getenv(apps[i].envName), apps[i].Model)
		apps[i].DeepModel = cmp.Or(os.Getenv(apps[i].envName+ENV_DEEP_SUFFIX), apps[i].DeepModel, apps[i].Model)
	}
	more := cmp.Or(strings.TrimSpace(os.Getenv(ENV_OPENCODE_MORE)), OPENCODE_MORE)
	if more == OPENCODE_MORE_OFF {
		return apps
	}
	first := apps[len(apps)-1]
	for _, model := range strings.Split(more, ",") {
		model = strings.TrimSpace(model)
		if model == "" || model == first.Model {
			continue
		}
		short := strings.TrimSuffix(strings.TrimPrefix(model, OPENCODE_MODEL_PATH), OPENCODE_FREE_SUFFIX)
		next := first
		next.ID, next.Name, next.Model, next.DeepModel = APP_OPENCODE+"-"+short, first.Name+" "+short, model, model
		apps = append(apps, next)
	}
	return apps
}

// Selected keeps the apps named in M24D_AI_APPS, or all of them when it is empty.
func Selected(apps []App) []App {
	want := strings.TrimSpace(os.Getenv(ENV_APPS))
	if want == "" {
		return apps
	}
	keep := map[string]bool{}
	for _, id := range strings.Split(want, ",") {
		keep[strings.TrimSpace(id)] = true
	}
	out := []App{}
	for _, a := range apps {
		if keep[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

// Path finds the app's executable: a real .exe first, since npm's .cmd shims mangle arguments.
func (a App) Path() (string, error) {
	for _, bin := range a.bins {
		if filepath.IsAbs(bin) {
			if info, err := os.Stat(bin); err == nil && !info.IsDir() {
				return bin, nil
			}
			continue
		}
		path, err := exec.LookPath(bin)
		if err != nil || strings.EqualFold(filepath.Ext(path), ".cmd") || strings.EqualFold(filepath.Ext(path), ".bat") {
			continue
		}
		return path, nil
	}
	return "", fmt.Errorf("%s is not installed on this machine", a.Via)
}

// claudeResult is the part of Claude Code's --output-format json that matters here.
type claudeResult struct {
	IsError          bool            `json:"is_error"`
	Result           string          `json:"result"`
	StructuredOutput json.RawMessage `json:"structured_output"`
}

func parseClaude(stdout []byte, _ string) (json.RawMessage, error) {
	var r claudeResult
	if err := json.Unmarshal(stdout, &r); err != nil {
		return nil, fmt.Errorf("unreadable answer: %w", err)
	}
	if r.IsError {
		return nil, errors.New(firstLine(r.Result))
	}
	if len(r.StructuredOutput) == 0 || string(r.StructuredOutput) == "null" {
		return parseLastObject([]byte(r.Result), "")
	}
	return r.StructuredOutput, nil
}

func parseAnswerFile(_ []byte, answerFile string) (json.RawMessage, error) {
	b, err := os.ReadFile(answerFile)
	if err != nil {
		return nil, errors.New("no answer written")
	}
	return parseLastObject(b, "")
}

// antigravityResult is the part of agy's --output-format json that matters here.
type antigravityResult struct {
	Status           string          `json:"status"`
	Response         string          `json:"response"`
	StructuredOutput json.RawMessage `json:"structured_output"`
}

func parseAntigravity(stdout []byte, _ string) (json.RawMessage, error) {
	var r antigravityResult
	obj, err := parseLastObject(stdout, "")
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(obj, &r); err != nil {
		return nil, fmt.Errorf("unreadable answer: %w", err)
	}
	if len(r.StructuredOutput) > 0 && string(r.StructuredOutput) != "null" {
		return r.StructuredOutput, nil
	}
	if r.Response == "" {
		return nil, fmt.Errorf("no answer (%s)", strings.ToLower(r.Status))
	}
	return parseLastObject([]byte(r.Response), "")
}

// parseLastObject takes the last top-level JSON object in the text, after any decoration the app printed.
func parseLastObject(stdout []byte, _ string) (json.RawMessage, error) {
	text := string(ansi.ReplaceAll(stdout, nil))
	var last json.RawMessage
	for i := 0; i < len(text); i++ {
		if text[i] != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(text[i:]))
		var obj json.RawMessage
		if dec.Decode(&obj) != nil {
			continue
		}
		last = obj
		i += int(dec.InputOffset()) - 1
	}
	if last == nil {
		return nil, errors.New("no JSON in the answer")
	}
	return last, nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
