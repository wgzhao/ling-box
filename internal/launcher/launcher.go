// Package launcher exposes ling-box tools to launcher applications such as
// Alfred, uTools and Raycast.
//
// The package is deliberately presentation-only: it knows how to turn a
// launcher query into an argv, how to run the existing lingbox commands, and
// how to shape the answer as Alfred Script Filter JSON. It never duplicates
// the tools' logic.
package launcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// Input modes describe how the rest of a query maps to a tool's arguments.
const (
	// InputNone means the tool takes no input (uuid, password).
	InputNone = "none"
	// InputSingle means the rest of the query is one argument (url, color).
	InputSingle = "single"
	// InputFields means the rest of the query is split into arguments
	// (ipcalc, date).
	InputFields = "fields"
	// InputStdin means the rest of the query is fed on stdin (json).
	InputStdin = "stdin"
)

// Output modes describe how a tool's answer is read back.
const (
	// OutputEnvelope means the command emits a result envelope.
	OutputEnvelope = "envelope"
	// OutputStdout means the command's stdout is the result.
	OutputStdout = "stdout"
)

// Tool describes one tool exposed to launchers. The exported fields are what
// `lingbox tools --json` publishes; the unexported fields describe how the
// adapter invokes the tool.
type Tool struct {
	ID            string   `json:"id"`
	Aliases       []string `json:"aliases"`
	Summary       string   `json:"summary"`
	Example       string   `json:"example"`
	Input         string   `json:"input"`
	Output        string   `json:"output"`
	RequiresInput bool     `json:"requires_input,omitempty"`
	LongRunning   bool     `json:"long_running,omitempty"`
	Interactive   bool     `json:"interactive,omitempty"`

	argv     []string
	dashDash bool
	timeout  time.Duration
}

// Timeout is how long the tool may run before it is considered stuck.
func (t *Tool) Timeout() time.Duration {
	if t.timeout > 0 {
		return t.timeout
	}
	return 3 * time.Second
}

var registry = []Tool{
	{
		ID:      "uuid",
		Aliases: []string{"uuid", "guid"},
		Summary: "Generate a UUID (v4)",
		Example: "lb uuid",
		Input:   InputNone,
		Output:  OutputEnvelope,
		argv:    []string{"uuid", "--json"},
	},
	{
		ID:      "password",
		Aliases: []string{"password", "pw", "pass"},
		Summary: "Generate a secure password",
		Example: "lb password",
		Input:   InputNone,
		Output:  OutputEnvelope,
		argv:    []string{"password", "--json"},
	},
	{
		ID:            "url",
		Aliases:       []string{"url", "urlencode"},
		Summary:       "URL-encode a string",
		Example:       "lb url hello world",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"url", "-e", "--json"},
		dashDash:      true,
	},
	{
		ID:            "base64",
		Aliases:       []string{"base64", "b64"},
		Summary:       "Base64-encode a string",
		Example:       "lb b64 Hello World",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"base64", "-e", "--json"},
		dashDash:      true,
	},
	{
		ID:            "unicode",
		Aliases:       []string{"unicode", "uni"},
		Summary:       "Encode text to \\uXXXX escapes",
		Example:       `lb uni 你好`,
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"unicode", "--json"},
		dashDash:      true,
	},
	{
		ID:            "ipcalc",
		Aliases:       []string{"ipcalc", "ip", "subnet", "cidr"},
		Summary:       "IPv4 subnet calculator",
		Example:       "lb ip 10.0.0.0/8",
		Input:         InputFields,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"ipcalc", "--json"},
		dashDash:      true,
	},
	{
		ID:            "color",
		Aliases:       []string{"color", "colour"},
		Summary:       "Convert a color between Hex, RGB and HSL",
		Example:       "lb color #FF0000",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"color", "--json"},
		dashDash:      true,
	},
	{
		ID:            "plate",
		Aliases:       []string{"plate", "carplate", "车牌"},
		Summary:       "Look up Chinese license plate regions",
		Example:       "lb plate 湘",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"plate", "--json"},
		dashDash:      true,
	},
	{
		ID:            "date",
		Aliases:       []string{"date"},
		Summary:       "Add days to a date or diff two dates",
		Example:       "lb date add 2026-01-01 10",
		Input:         InputFields,
		Output:        OutputStdout,
		RequiresInput: true,
		argv:          []string{"date"},
	},
	{
		ID:            "json",
		Aliases:       []string{"json", "jsonfmt"},
		Summary:       "Format JSON from stdin",
		Example:       `lb json {"a":1}`,
		Input:         InputStdin,
		Output:        OutputStdout,
		RequiresInput: true,
		argv:          []string{"json", "format"},
	},
	{
		ID:            "ssl",
		Aliases:       []string{"ssl", "tls", "scan"},
		Summary:       "Scan a host's TLS protocols and certificate",
		Example:       "lb ssl example.com",
		Input:         InputFields,
		Output:        OutputStdout,
		RequiresInput: true,
		LongRunning:   true,
		argv:          []string{"ssl", "host"},
		timeout:       20 * time.Second,
	},
	{
		ID:            "ipgeo",
		Aliases:       []string{"ipgeo", "geo", "ipinfo"},
		Summary:       "Look up IPv4/IPv6 geolocation (qqwry.ipdb)",
		Example:       "lb geo 8.8.8.8",
		Input:         InputFields,
		Output:        OutputStdout,
		RequiresInput: true,
		LongRunning:   true,
		argv:          []string{"ipgeo"},
		timeout:       90 * time.Second,
	},
	{
		ID:            "hash",
		Aliases:       []string{"hash", "digest", "sha256", "哈希", "摘要"},
		Summary:       "Hash a string with SHA-256",
		Example:       "lb hash abc",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"hash", "-a", "sha256", "--json"},
		dashDash:      true,
	},
	{
		ID:            "jwt",
		Aliases:       []string{"jwt", "token", "令牌"},
		Summary:       "Decode a JWT and inspect its claims",
		Example:       "lb jwt eyJhbGciOi...",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"jwt", "--json"},
		dashDash:      true,
	},
	{
		ID:            "otp",
		Aliases:       []string{"otp", "totp", "hotp", "2fa", "动态码", "验证码"},
		Summary:       "Generate a TOTP code from a base32 secret",
		Example:       "lb otp JBSWY3DPEHPK3PXP",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"otp", "--json"},
		dashDash:      true,
	},
	{
		ID:            "qrdecode",
		Aliases:       []string{"qrdecode", "qrread", "qr", "扫码", "二维码解码"},
		Summary:       "Decode a QR code image",
		Example:       "lb qr qrcode.png",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"qrdecode", "--json"},
		dashDash:      true,
	},
	{
		ID:            "text",
		Aliases:       []string{"text", "str", "case", "slug", "命名转换"},
		Summary:       "Convert text case, escapes, width, or stats",
		Example:       "lb text snake Hello World",
		Input:         InputFields,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"text", "--json"},
		dashDash:      true,
	},
	{
		ID:            "ts",
		Aliases:       []string{"ts", "timestamp", "unix", "时间戳"},
		Summary:       "Convert Unix timestamps and dates",
		Example:       "lb ts 1735689600",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"date", "ts", "--json"},
		dashDash:      true,
	},
	{
		ID:            "cron",
		Aliases:       []string{"cron", "crontab", "schedule", "定时", "定时任务"},
		Summary:       "Explain a cron expression and show next runs",
		Example:       "lb cron */5 * * * *",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"cron", "--json"},
		dashDash:      true,
	},
	{
		ID:            "cnnum",
		Aliases:       []string{"cnnum", "zhnum", "chinesenum", "中文数字"},
		Summary:       "Convert Arabic and Chinese numerals",
		Example:       "lb cnnum 123",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"cnnum", "--json"},
		dashDash:      true,
	},
	{
		ID:            "rmb",
		Aliases:       []string{"rmb", "daxie", "大写金额", "人民币大写"},
		Summary:       "Convert a number to financial Chinese numerals",
		Example:       "lb rmb 123",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"cnnum", "--style", "upper", "--json"},
		dashDash:      true,
	},
	{
		ID:            "lunar",
		Aliases:       []string{"lunar", "nongli", "农历", "阴历"},
		Summary:       "Convert a solar date to the Chinese lunar calendar",
		Example:       "lb lunar 2025-01-29",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"date", "lunar", "--json"},
		dashDash:      true,
	},
	{
		ID:            "solar",
		Aliases:       []string{"solar", "lunar2solar", "公历", "阳历"},
		Summary:       "Convert a lunar date to the solar calendar",
		Example:       "lb solar 2025-01-01",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"date", "lunar", "--lunar", "--json"},
		dashDash:      true,
	},
	{
		ID:            "idcard",
		Aliases:       []string{"idcard", "shenfenzheng", "身份证", "身份证校验"},
		Summary:       "Validate a Chinese ID card number",
		Example:       "lb idcard 11010519491231002X",
		Input:         InputSingle,
		Output:        OutputEnvelope,
		RequiresInput: true,
		argv:          []string{"idcard", "validate", "--json"},
		dashDash:      true,
	},
	{
		ID:      "idcardgen",
		Aliases: []string{"idcardgen", "idgen", "身份证生成", "测试身份证"},
		Summary: "Generate a synthetic Chinese ID number",
		Example: "lb idcardgen",
		Input:   InputNone,
		Output:  OutputEnvelope,
		argv:    []string{"idcard", "generate", "--json"},
	},
}

// Tools returns the public metadata for every supported tool.
func Tools() []Tool {
	out := make([]Tool, len(registry))
	copy(out, registry)
	return out
}

// Suggestions returns the tool list filtered by a query.
func Suggestions(query string) []Item { return suggestions(query) }

// ArgvAndStdin returns the child-process invocation for this query.
func (q Query) ArgvAndStdin() ([]string, string) { return q.argvAndStdin() }

// ResultItem turns a completed child-process output into a launcher item.
func ResultItem(t *Tool, out string) Item { return resultItem(t, out) }

// ErrorItem turns a failure into a launcher item.
func ErrorItem(tool string, err error) Item { return errorItem(tool, err) }

// HintItem asks the user for a tool's required input.
func HintItem(t *Tool, alias string) Item { return hintItem(t, alias) }

// Query is a parsed launcher query.
type Query struct {
	Tool  *Tool
	Alias string // the token that matched the tool
	Rest  string // everything after the tool token, inner spaces preserved
}

// Parse splits a query into a tool token and its input.
func Parse(q string) Query {
	q = strings.TrimSpace(q)
	if q == "" {
		return Query{}
	}
	token, rest := q, ""
	if i := strings.IndexAny(q, " \t"); i >= 0 {
		token, rest = q[:i], strings.TrimLeft(q[i:], " \t")
	}
	t, alias := findByAlias(token)
	return Query{Tool: t, Alias: alias, Rest: rest}
}

func findByAlias(token string) (*Tool, string) {
	token = strings.ToLower(strings.TrimSpace(token))
	for i := range registry {
		for _, alias := range registry[i].Aliases {
			if strings.EqualFold(alias, token) {
				return &registry[i], alias
			}
		}
	}
	return nil, ""
}

// Runner executes argv and returns stdout. stdin is empty unless the tool
// reads its input from stdin.
type Runner func(argv []string, stdin string) (string, error)

// Build turns a launcher query into Alfred items.
func Build(query string, run Runner) []Item {
	q := Parse(query)
	if q.Tool == nil {
		return suggestions(query)
	}
	t := q.Tool
	if t.LongRunning || t.Interactive {
		return []Item{{
			UID:      "unsupported:" + t.ID,
			Title:    t.ID + " — " + t.Summary,
			Subtitle: "Not available in the palette yet; run it in a terminal",
			Valid:    false,
		}}
	}
	if t.RequiresInput && q.Rest == "" {
		return []Item{hintItem(t, q.Alias)}
	}
	argv, stdin := q.argvAndStdin()
	out, err := run(argv, stdin)
	if err != nil {
		return []Item{errorItem(t.ID, err)}
	}
	return []Item{resultItem(t, out)}
}

func (q Query) argvAndStdin() ([]string, string) {
	t := q.Tool
	argv := append([]string(nil), t.argv...)
	switch t.Input {
	case InputSingle:
		if t.dashDash {
			argv = append(argv, "--")
		}
		argv = append(argv, q.Rest)
	case InputFields:
		if t.dashDash {
			argv = append(argv, "--")
		}
		argv = append(argv, strings.Fields(q.Rest)...)
	case InputStdin:
		return argv, q.Rest
	}
	return argv, ""
}

func resultItem(t *Tool, out string) Item {
	text, copy := out, out
	if t.Output == OutputEnvelope {
		var e struct {
			OK    bool   `json:"ok"`
			Text  string `json:"text"`
			Copy  string `json:"copy"`
			Error string `json:"error"`
		}
		if err := json.Unmarshal([]byte(out), &e); err != nil {
			return errorItem(t.ID, fmt.Errorf("invalid result from %s: %w", t.ID, err))
		}
		if !e.OK {
			if e.Error == "" {
				e.Error = "tool returned an error"
			}
			return errorItem(t.ID, errors.New(e.Error))
		}
		text, copy = e.Text, e.Copy
	}

	text = strings.TrimRight(text, "\n")
	copy = strings.TrimRight(copy, "\n")
	if copy == "" {
		copy = text
	}
	if text == "" {
		text = copy
	}
	if text == "" {
		return errorItem(t.ID, errors.New("tool returned no output"))
	}

	title := firstLine(text)
	switch t.ID {
	case "ipcalc":
		// The first line carries the binary breakdown; the network line is the
		// useful summary in a one-line Alfred row.
		if line := lineWithPrefix(text, "Network:"); line != "" {
			if f := strings.Fields(line); len(f) >= 2 {
				title = f[0] + " " + f[1]
			}
		}
	case "json":
		if title == "{" || title == "[" {
			title = fmt.Sprintf("Formatted JSON (%d lines)", strings.Count(text, "\n")+1)
		}
	case "ipgeo":
		// The first line is the "IP Location" header; the first data row is
		// the useful one-line summary.
		for _, line := range strings.Split(text, "\n")[1:] {
			if line = strings.TrimSpace(line); line != "" {
				title = line
				break
			}
		}
	case "cron":
		if line := lineWithPrefix(text, "Next run"); line != "" {
			if i := strings.IndexByte(line, ':'); i >= 0 {
				title = strings.TrimSpace(line[i+1:])
			}
		}
	}
	title = truncate(title, 120)

	return Item{
		UID:      t.ID,
		Title:    title,
		Subtitle: t.ID + " · Enter to copy",
		Arg:      copy,
		Valid:    true,
		Text:     &Text{Copy: copy, Largetype: text},
	}
}

func hintItem(t *Tool, alias string) Item {
	if alias == "" {
		alias = t.ID
	}
	return Item{
		UID:          "hint:" + t.ID,
		Title:        t.ID + " — " + t.Summary,
		Subtitle:     "Type input · e.g. " + t.Example,
		Autocomplete: alias + " ",
		Valid:        false,
	}
}

func errorItem(tool string, err error) Item {
	// Cobra appends the whole usage block to argument errors. A one-line
	// subtitle is what Alfred can render, so keep the first meaningful line.
	msg := firstMeaningfulLine(err.Error())
	if msg == "" {
		msg = "unknown error"
	}
	return Item{
		UID:      "error:" + tool,
		Title:    "Error · " + tool,
		Subtitle: truncate(msg, 200),
		Valid:    false,
	}
}

func firstMeaningfulLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func suggestions(query string) []Item {
	q := strings.ToLower(strings.TrimSpace(query))
	type scored struct {
		t     *Tool
		score int
	}
	var matches []scored
	for i := range registry {
		if score := matchScore(&registry[i], q); score > 0 {
			matches = append(matches, scored{&registry[i], score})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		return matches[i].t.ID < matches[j].t.ID
	})

	items := make([]Item, 0, len(matches))
	for _, m := range matches {
		items = append(items, Item{
			UID:          "tool:" + m.t.ID,
			Title:        m.t.ID + " — " + m.t.Summary,
			Subtitle:     m.t.Example,
			Autocomplete: m.t.ID + " ",
			Valid:        false,
		})
	}
	if len(items) == 0 {
		items = append(items, Item{
			Title:    "No matching tool",
			Subtitle: "Try: lb uuid, lb ip 10.0.0.0/8, lb b64 hello",
			Valid:    false,
		})
	}
	return items
}

func matchScore(t *Tool, q string) int {
	if q == "" {
		return 1
	}
	best := 0
	for _, alias := range append([]string{t.ID}, t.Aliases...) {
		alias = strings.ToLower(alias)
		switch {
		case alias == q:
			return 100
		case strings.HasPrefix(alias, q):
			best = max(best, 80)
		case strings.Contains(alias, q):
			best = max(best, 60)
		}
	}
	if strings.Contains(strings.ToLower(t.Summary), q) {
		best = max(best, 40)
	}
	return best
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return strings.TrimSpace(s)
}

// lineWithPrefix returns the first trimmed line that starts with prefix.
func lineWithPrefix(s, prefix string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, prefix) {
			return line
		}
	}
	return ""
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-3]) + "..."
}

// Text is Alfred's item text object.
type Text struct {
	Copy      string `json:"copy,omitempty"`
	Largetype string `json:"largetype,omitempty"`
}

// Item is one Alfred Script Filter result.
type Item struct {
	UID          string `json:"uid,omitempty"`
	Title        string `json:"title"`
	Subtitle     string `json:"subtitle,omitempty"`
	Arg          string `json:"arg,omitempty"`
	Autocomplete string `json:"autocomplete,omitempty"`
	Valid        bool   `json:"valid"`
	Text         *Text  `json:"text,omitempty"`
}

// Response is the launcher response document. Rerun is Alfred's polling
// interval in seconds; generic consumers poll on the same signal.
type Response struct {
	Items []Item  `json:"items"`
	Rerun float64 `json:"rerun,omitempty"`
}
