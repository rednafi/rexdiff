package tui

import (
	"cmp"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// Layout is the way a diff is laid out on screen.
type Layout string

// The supported layouts.
const (
	LayoutUnified Layout = "unified"
	LayoutSplit   Layout = "split"
)

// Scope selects what the Changes tab compares the working tree with.
type Scope string

// The scopes that the config can set. Each comment names the base of the
// comparison.
const (
	ScopeUncommitted Scope = "uncommitted" // HEAD
	ScopeBranch      Scope = "branch"      // the base branch
	ScopeLastTurn    Scope = "last-turn"   // the start of the last agent turn
)

type markdownView string

const (
	markdownViewSource   markdownView = "source"
	markdownViewRendered markdownView = "rendered"
)

// editorPlacement is where e opens a terminal editor inside Rex.
type editorPlacement string

const (
	editorPlacementRight editorPlacement = "right"
	editorPlacementDown  editorPlacement = "down"
	editorPlacementFloat editorPlacement = "float"
)

type position string

const (
	positionRight  position = "right"
	positionBottom position = "bottom"
	positionLeft   position = "left"
	positionTop    position = "top"
)

func (p position) next() position {
	return positions[(slices.Index(positions, p)+1)%len(positions)]
}

func (p position) stacked() bool { return p == positionTop || p == positionBottom }

// The values that each setting accepts, in error message order.
var (
	layouts          = []Layout{LayoutUnified, LayoutSplit}
	configScopes     = []Scope{ScopeUncommitted, ScopeBranch, ScopeLastTurn}
	markdownViews    = []markdownView{markdownViewSource, markdownViewRendered}
	positions        = []position{positionRight, positionBottom, positionLeft, positionTop}
	editorPlacements = []editorPlacement{editorPlacementRight, editorPlacementDown, editorPlacementFloat}
)

// config holds the rexdiff settings. The toggle action reads rexdiff.lua
// next to the Rex init.lua. It passes the settings as JSON in --config.
type config struct {
	Layout       Layout `json:"layout"`
	DefaultScope Scope  `json:"default_scope"`
	ReviewPrefix string `json:"review_prefix"`
	Editor       string `json:"editor"`
	// DiffEditor is "" to use the diff mode of the editor.
	DiffEditor string `json:"diff_editor"`
	// EditorPlacement applies only to a terminal editor inside Rex.
	EditorPlacement editorPlacement `json:"editor_placement"`
	URLOpener       string          `json:"url_opener"`
	MarkdownView    markdownView    `json:"markdown_view"`
	FileList        position        `json:"file_list"`
	// FileListWidth is in columns. It is 0 if not set.
	FileListWidth int  `json:"file_list_width"`
	DiffSigns     bool `json:"diff_signs"`
	// FocusAgent nil means true.
	FocusAgent  *bool       `json:"focus_agent_after_send"`
	GitHubHost  string      `json:"github_host"`
	GitLabHost  string      `json:"gitlab_host"`
	AzureHost   string      `json:"azure_devops_host"`
	Keybindings keybindings `json:"keybindings"`
}

// keybindings maps an action name to its keys. A nil list keeps the
// default keys.
type keybindings map[string][]string

// oldNames maps the former names of actions to their current names.
var oldNames = [][2]string{
	{"list-wider", "navigator-grow"},
	{"list-narrower", "navigator-shrink"},
	{"preview", "rendered"},
}

func (kb keybindings) useOldNames() error {
	for _, n := range oldNames {
		old, name := n[0], n[1]
		keys := kb[old]
		delete(kb, old)
		switch {
		case keys == nil:
		case kb[name] != nil:
			return fmt.Errorf("invalid value for keybindings: %q and %q name the same action",
				name, old)
		default:
			kb[name] = keys
		}
	}
	return nil
}

// unknownName returns the first name in kb that is not a configurable
// action, or "".
func (kb keybindings) unknownName() string {
	for _, name := range slices.Sorted(maps.Keys(kb)) {
		known := slices.ContainsFunc(keyActions, func(a keyAction) bool {
			return a.name == name && !a.fixed
		}) || slices.ContainsFunc(oldNames, func(n [2]string) bool { return n[0] == name })
		if !known {
			return name
		}
	}
	return ""
}

const minNavigatorWidth = 16

func defaultConfig() config {
	return config{
		Layout:          LayoutUnified,
		DefaultScope:    ScopeUncommitted,
		EditorPlacement: editorPlacementRight,
		MarkdownView:    markdownViewSource,
		FileList:        positionRight,
	}
}

func parseConfig(text string) (config, error) {
	c := defaultConfig()
	if text == "" {
		return c, nil
	}
	// set records which keys the text sets, so that a blank value is an
	// error only when the user sets it.
	var set map[string]jsontext.Value
	if err := json.Unmarshal([]byte(text), &set); err != nil {
		return config{}, configError(err)
	}
	if err := json.Unmarshal([]byte(text), &c, json.RejectUnknownMembers(true)); err != nil {
		return config{}, configError(err)
	}
	if name := c.Keybindings.unknownName(); name != "" {
		return config{}, fmt.Errorf("config: unknown key %q", "keybindings."+name)
	}
	if err := c.Keybindings.useOldNames(); err != nil {
		return config{}, fmt.Errorf("config: %w", err)
	}
	if err := c.validate(set); err != nil {
		return config{}, fmt.Errorf("config: %w", err)
	}
	return c, nil
}

func configError(err error) error {
	se, ok := errors.AsType[*json.SemanticError](err)
	if !ok {
		return fmt.Errorf("config: %w", err)
	}
	key := strings.Join(slices.Collect(se.JSONPointer.Tokens()), ".")
	if errors.Is(err, json.ErrUnknownName) {
		return fmt.Errorf("config: unknown key %q", key)
	}
	if key == "" || se.GoType == nil {
		return errors.New("config: expected a table of settings")
	}
	want, got := "a table", jsonKinds[se.JSONKind]
	switch se.GoType.Kind() {
	case reflect.String:
		want = "text"
	case reflect.Int:
		want = "a whole number"
		if se.JSONKind == '0' {
			got = string(se.JSONValue)
		}
	case reflect.Bool:
		want = "true or false"
	case reflect.Slice:
		want = "a list of keys" // an empty Lua table encodes as a JSON object
	}
	return fmt.Errorf("config: invalid value for %s: expected %s, not %s",
		key, want, got)
}

var jsonKinds = map[jsontext.Kind]string{
	'"': "text",
	'0': "a number",
	'{': "a table",
	'[': "a list",
	't': "a boolean",
	'f': "a boolean",
	'n': "nil",
}

func (c config) validate(set map[string]jsontext.Value) error {
	return cmp.Or(c.validateChoices(set), c.validateTexts(set), c.validateHosts(set), c.validateKeybindings())
}

func (c config) validateChoices(set map[string]jsontext.Value) error {
	if err := cmp.Or(
		validateChoice("layout", c.Layout, layouts),
		validateChoice("default_scope", c.DefaultScope, configScopes),
		validateChoice("markdown_view", c.MarkdownView, markdownViews),
		validateChoice("editor_placement", c.EditorPlacement, editorPlacements),
		validateChoice("file_list", c.FileList, positions),
	); err != nil {
		return err
	}
	if set["file_list_width"] != nil && c.FileListWidth < minNavigatorWidth {
		want := strconv.Itoa(minNavigatorWidth) + " or more"
		return invalidError("file_list_width", want, strconv.Itoa(c.FileListWidth))
	}
	return nil
}

func (c config) validateTexts(set map[string]jsontext.Value) error {
	commands := []struct {
		key, value, want string
		known            []string
	}{
		{
			key:   "editor",
			value: c.Editor,
			want:  "a command with only {file} and {line}",
			known: []string{"file", "line"},
		},
		{
			key:   "diff_editor",
			value: c.DiffEditor,
			want:  "a command with only {old}, {new} and {line}",
			known: []string{"old", "new", "line"},
		},
		{
			key:   "url_opener",
			value: c.URLOpener,
			want:  "a command with only {url}",
			known: []string{"url"},
		},
	}
	for _, k := range commands {
		blank := set[k.key] != nil && strings.TrimSpace(k.value) == ""
		if blank || !hasOnlyPlaceholders(k.value, k.known...) {
			return invalidError(k.key, k.want, k.value)
		}
	}
	if strings.Contains(c.DiffEditor, "{old}") != strings.Contains(c.DiffEditor, "{new}") {
		return invalidError("diff_editor", "a command with both {old} and {new}, or neither", c.DiffEditor)
	}
	w := splitWords(c.URLOpener)
	noProgram := len(w) == 0 || w[0] == "" || strings.Contains(w[0], "{url}")
	if c.URLOpener != "" && noProgram {
		return invalidError("url_opener", "a command that names a program first", c.URLOpener)
	}
	if set["review_prefix"] != nil && strings.TrimSpace(c.ReviewPrefix) == "" {
		return invalidError("review_prefix", "text", c.ReviewPrefix)
	}
	return nil
}

func (c config) validateHosts(set map[string]jsontext.Value) error {
	hosts := []struct{ key, value string }{
		{"github_host", c.GitHubHost},
		{"gitlab_host", c.GitLabHost},
		{"azure_devops_host", c.AzureHost},
	}
	for _, k := range hosts {
		if set[k.key] != nil && !isHostname(k.value) {
			return invalidError(k.key, "a bare hostname", k.value)
		}
	}
	return nil
}

func (c config) validateKeybindings() error {
	k := defaultKeys()
	bs := k.bindings(c.Keybindings)
	for _, b := range bs {
		if b.keys == nil {
			continue
		}
		want := "a list of keys, each a character or a named key (" + keyNames() +
			"), alone or after ctrl+ or alt+"
		if len(b.keys) == 0 {
			return invalidError("keybindings."+b.name, want, "[]")
		}
		for _, s := range b.keys {
			if _, ok := keyName(s); !ok {
				return invalidError("keybindings."+b.name, want, s)
			}
		}
	}
	k.applyConfig(c.Keybindings)
	first := map[string]string{}
	for _, b := range bs {
		for _, key := range b.key.Keys() {
			switch a, ok := first[key]; {
			case ok && a == b.name:
				return fmt.Errorf("invalid value for keybindings: %q is bound twice to %q",
					settingKeyName(key), b.name)
			case ok:
				return fmt.Errorf("invalid value for keybindings: %q is bound to both %q and %q",
					settingKeyName(key), a, b.name)
			}
			first[key] = b.name
		}
	}
	return nil
}

func invalidError(key, want, value string) error {
	return fmt.Errorf("invalid value for %s: expected %s, not %q", key, want, value)
}

func hasOnlyPlaceholders(command string, known ...string) bool {
	for _, rest, ok := strings.Cut(command, "{"); ok; _, rest, ok = strings.Cut(rest, "{") {
		name, _, closed := strings.Cut(rest, "}")
		if !closed || !slices.Contains(known, name) {
			return false
		}
	}
	return true
}

// The maximum lengths of a DNS name and of one of its labels (RFC 1035).
const (
	maxHostname  = 253
	maxHostLabel = 63
)

func isHostname(s string) bool {
	if len(s) > maxHostname {
		return false
	}
	for label := range strings.SplitSeq(s, ".") {
		if !isHostLabel(label) {
			return false
		}
	}
	return true
}

func isHostLabel(s string) bool {
	if s == "" || len(s) > maxHostLabel || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	return !strings.ContainsFunc(s, func(r rune) bool {
		letter := 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
		return !letter && !('0' <= r && r <= '9') && r != '-'
	})
}

func (c config) focusesAgent() bool { return c.FocusAgent == nil || *c.FocusAgent }

func validateChoice[T ~string](key string, value T, allowed []T) error {
	if slices.Contains(allowed, value) {
		return nil
	}
	want := make([]string, len(allowed))
	for i, a := range allowed {
		want[i] = string(a)
	}
	return invalidError(key, "one of "+strings.Join(want, ", "), string(value))
}
