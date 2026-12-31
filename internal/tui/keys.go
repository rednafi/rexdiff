package tui

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

// keyMap fields match the actions in the keybindings setting, such as
// NextHunk for next-hunk.
type keyMap struct {
	Down, Up, PageDown, PageUp, HalfDown, HalfUp, Top, Bottom key.Binding
	Collapse, Expand, NextHunk, PrevHunk, NextFile, PrevFile  key.Binding
	Focus                                                     key.Binding

	ScopeUncommitted, ScopeBranch, ScopeLastTurn, ScopeCommits key.Binding
	BasePick, CommitPick, SwitchSubmodule                      key.Binding
	TabChanges, TabAllFiles, TabPR                             key.Binding

	Select, Comment, Edit, EditDiff, Delete, NextComment, PrevComment key.Binding
	Comments, Send, Copy                                              key.Binding

	Search, Find, GotoLine, Rendered, Split, Wrap                    key.Binding
	NavigatorPosition, NavigatorHide, NavigatorGrow, NavigatorShrink key.Binding
	OpenPR, Refresh, Keys, Quit, QuitDiscard                         key.Binding
	Update                                                           key.Binding

	SaveComment, InsertNewline, Cancel key.Binding
}

func bind(keys []string, helpKey, desc string) key.Binding {
	return key.NewBinding(key.WithKeys(keys...), key.WithHelp(helpKey, desc))
}

type keyAction struct {
	name          string // "" for a key of the comment box
	keys          []string
	helpKey, help string
	field         func(*keyMap) *key.Binding
	fixed         bool // the config may not rebind it
	// yields gives up a default key that the config binds to another action.
	// An action from a later version needs it, or the settings of a user who
	// already uses the key stop rexdiff.
	yields bool
	// handle is nil if the key does nothing when no box is open.
	handle   func(*model) tea.Cmd
	keepView bool
}

// keyActions is in the order that keybinding errors name them. A shared
// help label such as "j/k move" belongs to the first action of its group.
var keyActions []keyAction

func init() {
	keyActions = []keyAction{
		{
			name: "down",
			keys: []string{"j", "down"}, helpKey: "j/k", help: "move",
			field:  func(k *keyMap) *key.Binding { return &k.Down },
			handle: (*model).onDown,
		},
		{
			name: "up",
			keys: []string{"k", "up"}, helpKey: "k", help: "up",
			field:  func(k *keyMap) *key.Binding { return &k.Up },
			handle: (*model).onUp,
		},
		{
			name: "next-hunk",
			keys: []string{"]"}, helpKey: "]/[", help: "next/prev change",
			field:  func(k *keyMap) *key.Binding { return &k.NextHunk },
			handle: (*model).onNextHunk,
		},
		{
			name: "prev-hunk",
			keys: []string{"["}, helpKey: "[", help: "prev change",
			field:  func(k *keyMap) *key.Binding { return &k.PrevHunk },
			handle: (*model).onPrevHunk,
		},
		{
			name: "next-file",
			keys: []string{"f"}, helpKey: "f/F", help: "next/prev file",
			field:  func(k *keyMap) *key.Binding { return &k.NextFile },
			handle: (*model).onNextFile,
		},
		{
			name: "prev-file",
			keys: []string{"F"}, helpKey: "F", help: "prev file",
			field:  func(k *keyMap) *key.Binding { return &k.PrevFile },
			handle: (*model).onPrevFile,
		},
		{
			name: "collapse",
			keys: []string{"left"}, helpKey: "←/→", help: "scroll sideways",
			field:  func(k *keyMap) *key.Binding { return &k.Collapse },
			handle: (*model).onCollapse,
		},
		{
			name: "expand",
			keys: []string{"right"}, helpKey: "→", help: "scroll right",
			field:  func(k *keyMap) *key.Binding { return &k.Expand },
			handle: (*model).onExpand,
		},
		{
			name: "page-up",
			keys: []string{"pgup"}, helpKey: "pgup/pgdn", help: "page up/down",
			field:  func(k *keyMap) *key.Binding { return &k.PageUp },
			handle: (*model).onPageUp,
		},
		{
			name: "page-down",
			keys: []string{"pgdown"}, helpKey: "pgdn", help: "page down",
			field:  func(k *keyMap) *key.Binding { return &k.PageDown },
			handle: (*model).onPageDown,
		},
		{
			name: "half-up",
			keys: []string{"ctrl+u"}, helpKey: "ctrl+u", help: "half page up",
			field:  func(k *keyMap) *key.Binding { return &k.HalfUp },
			handle: (*model).onHalfUp,
		},
		{
			name: "half-down",
			keys: []string{"ctrl+d"}, helpKey: "ctrl+d/u", help: "half page",
			field:  func(k *keyMap) *key.Binding { return &k.HalfDown },
			handle: (*model).onHalfDown,
		},
		{
			name: "top",
			keys: []string{"home"}, helpKey: "home/end", help: "top/bottom",
			field:  func(k *keyMap) *key.Binding { return &k.Top },
			handle: (*model).onTop,
			yields: true,
		},
		{
			name: "bottom",
			keys: []string{"end"}, helpKey: "end", help: "bottom",
			field:  func(k *keyMap) *key.Binding { return &k.Bottom },
			handle: (*model).onBottom,
			yields: true,
		},
		{
			name: "focus",
			keys: []string{"tab"}, helpKey: "tab", help: "switch pane",
			field:  func(k *keyMap) *key.Binding { return &k.Focus },
			handle: (*model).onFocus,
		},
		{
			name: "scope-uncommitted",
			keys: []string{"u"}, helpKey: "u", help: "uncommitted",
			field:  func(k *keyMap) *key.Binding { return &k.ScopeUncommitted },
			handle: (*model).onScopeUncommitted,
		},
		{
			name: "scope-branch",
			keys: []string{"b"}, helpKey: "b", help: "branch",
			field:  func(k *keyMap) *key.Binding { return &k.ScopeBranch },
			handle: (*model).onScopeBranch,
		},
		{
			name: "scope-last-turn",
			keys: []string{"t"}, helpKey: "t", help: "last turn",
			field:  func(k *keyMap) *key.Binding { return &k.ScopeLastTurn },
			handle: (*model).onScopeLastTurn,
		},
		{
			name: "scope-commits",
			keys: []string{"g"}, helpKey: "g", help: "commits",
			field:  func(k *keyMap) *key.Binding { return &k.ScopeCommits },
			handle: (*model).onScopeCommits,
		},
		{
			name: "base-pick",
			keys: []string{"B"}, helpKey: "B", help: "pick base branch",
			field:  func(k *keyMap) *key.Binding { return &k.BasePick },
			handle: (*model).openBasePicker,
		},
		{
			name: "commit-pick",
			keys: []string{"G"}, helpKey: "G", help: "pick commits",
			field:  func(k *keyMap) *key.Binding { return &k.CommitPick },
			handle: (*model).openCommitPicker,
		},
		{
			name: "switch-submodule",
			keys: []string{"R"}, helpKey: "R", help: "switch submodule",
			field:  func(k *keyMap) *key.Binding { return &k.SwitchSubmodule },
			handle: (*model).openSubmodulePicker,
		},
		{
			name: "tab-changes",
			keys: []string{"1"}, helpKey: "1/2/3", help: "changes/files/PR",
			field:  func(k *keyMap) *key.Binding { return &k.TabChanges },
			handle: (*model).onTabChanges,
		},
		{
			name: "tab-all-files",
			keys: []string{"2"}, helpKey: "2", help: "all files",
			field:  func(k *keyMap) *key.Binding { return &k.TabAllFiles },
			handle: (*model).onTabAllFiles,
		},
		{
			name: "tab-pr",
			keys: []string{"3"}, helpKey: "3", help: "PR",
			field:  func(k *keyMap) *key.Binding { return &k.TabPR },
			handle: (*model).onTabPR,
		},
		{
			name: "wrap",
			keys: []string{"w"}, helpKey: "w", help: "wrap lines",
			field:  func(k *keyMap) *key.Binding { return &k.Wrap },
			handle: (*model).onWrap,
		},
		{
			name: "rendered",
			keys: []string{"m"}, helpKey: "m", help: "rendered markdown",
			field:  func(k *keyMap) *key.Binding { return &k.Rendered },
			handle: (*model).onRendered,
		},
		{
			name: "split",
			keys: []string{"|"}, helpKey: "|", help: "side by side",
			field:  func(k *keyMap) *key.Binding { return &k.Split },
			handle: (*model).onSplit,
		},
		{
			name: "navigator-position",
			keys: []string{"p"}, helpKey: "p", help: "move list",
			field:  func(k *keyMap) *key.Binding { return &k.NavigatorPosition },
			handle: (*model).onNavigatorPosition,
		},
		{
			name: "navigator-hide",
			keys: []string{"z"}, helpKey: "z", help: "hide list",
			field:  func(k *keyMap) *key.Binding { return &k.NavigatorHide },
			handle: (*model).onNavigatorHide,
		},
		{
			name: "navigator-grow",
			keys: []string{"<"}, helpKey: "</>", help: "resize list",
			field:  func(k *keyMap) *key.Binding { return &k.NavigatorGrow },
			handle: (*model).onNavigatorGrow,
		},
		{
			name: "navigator-shrink",
			keys: []string{">"}, helpKey: ">", help: "narrow list",
			field:  func(k *keyMap) *key.Binding { return &k.NavigatorShrink },
			handle: (*model).onNavigatorShrink,
		},
		{
			name: "select",
			keys: []string{"v"}, helpKey: "v", help: "select lines",
			field:  func(k *keyMap) *key.Binding { return &k.Select },
			handle: (*model).onSelect,
		},
		{
			name: "comment",
			keys: []string{"c"}, helpKey: "c", help: "comment",
			field:  func(k *keyMap) *key.Binding { return &k.Comment },
			handle: (*model).onComment,
		},
		{
			name: "edit",
			keys: []string{"e"}, helpKey: "e", help: "edit comment/open editor",
			field:  func(k *keyMap) *key.Binding { return &k.Edit },
			handle: (*model).onEdit,
		},
		{
			name: "edit-diff",
			keys: []string{"E"}, helpKey: "E", help: "open diff in editor",
			field:  func(k *keyMap) *key.Binding { return &k.EditDiff },
			handle: (*model).onEditDiff,
			yields: true,
		},
		{
			name: "delete",
			keys: []string{"d"}, helpKey: "d", help: "delete comment",
			field:  func(k *keyMap) *key.Binding { return &k.Delete },
			handle: (*model).onDelete,
		},
		{
			name: "next-comment",
			keys: []string{"n"}, helpKey: "n/N", help: "next/prev comment",
			field:  func(k *keyMap) *key.Binding { return &k.NextComment },
			handle: (*model).onNextComment,
		},
		{
			name: "prev-comment",
			keys: []string{"N"}, helpKey: "N", help: "prev comment",
			field:  func(k *keyMap) *key.Binding { return &k.PrevComment },
			handle: (*model).onPrevComment,
		},
		{
			name: "comments",
			keys: []string{"l"}, helpKey: "l", help: "list comments",
			field:  func(k *keyMap) *key.Binding { return &k.Comments },
			handle: (*model).onComments,
		},
		{
			name: "search",
			keys: []string{"/"}, helpKey: "/", help: "search files and code",
			field:  func(k *keyMap) *key.Binding { return &k.Search },
			handle: (*model).onSearch,
		},
		{
			name: "find",
			keys: []string{"ctrl+f"}, helpKey: "ctrl+f", help: "find in file",
			field:  func(k *keyMap) *key.Binding { return &k.Find },
			handle: (*model).openFind,
		},
		{
			name: "goto-line",
			keys: []string{":"}, helpKey: ":", help: "go to line",
			field:  func(k *keyMap) *key.Binding { return &k.GotoLine },
			handle: (*model).onGotoLine,
		},
		{
			name: "keys",
			keys: []string{"?"}, helpKey: "?", help: "all keys",
			field:  func(k *keyMap) *key.Binding { return &k.Keys },
			handle: (*model).onKeys,
		},
		{
			name: "send",
			keys: []string{"s", "S"}, helpKey: "s", help: "send to agent",
			field:  func(k *keyMap) *key.Binding { return &k.Send },
			handle: (*model).startSend,
		},
		{
			name: "copy",
			keys: []string{"y", "Y"}, helpKey: "y", help: "copy comments",
			field:  func(k *keyMap) *key.Binding { return &k.Copy },
			handle: (*model).onCopy,
		},
		{
			name: "open-pr",
			keys: []string{"o"}, helpKey: "o", help: "open PR in browser",
			field:  func(k *keyMap) *key.Binding { return &k.OpenPR },
			handle: (*model).onOpenPR,
		},
		{
			name: "refresh",
			keys: []string{"r"}, helpKey: "r", help: "refresh",
			field:  func(k *keyMap) *key.Binding { return &k.Refresh },
			handle: (*model).onRefresh,
		},
		{
			name: "quit",
			keys: []string{"q"}, helpKey: "q", help: "quit",
			field:    func(k *keyMap) *key.Binding { return &k.Quit },
			handle:   (*model).onQuit,
			keepView: true,
		},
		{
			name: "quit-discard",
			keys: []string{"Q"}, helpKey: "Q", help: "quit, drop comments",
			field: func(k *keyMap) *key.Binding { return &k.QuitDiscard },
			// Only the prompt of the quit key drops comments, so that one key
			// press cannot lose them.
			handle:   (*model).onQuit,
			keepView: true,
		},
		{
			name: "update",
			keys: []string{"U"}, helpKey: "U", help: "update rexdiff",
			field:  func(k *keyMap) *key.Binding { return &k.Update },
			handle: (*model).onUpdate,
			fixed:  true,
		},
		{
			keys: []string{"enter"}, helpKey: "enter", help: "save",
			field:  func(k *keyMap) *key.Binding { return &k.SaveComment },
			handle: (*model).onEnter, // for the file list
		},
		{
			keys: []string{"shift+enter", "alt+enter", "ctrl+j"}, helpKey: "shift+enter", help: "new line",
			field: func(k *keyMap) *key.Binding { return &k.InsertNewline },
		},
		{
			keys: []string{"esc"}, helpKey: "esc", help: "cancel",
			field:  func(k *keyMap) *key.Binding { return &k.Cancel },
			handle: (*model).onCancel,
		},
	}
}

func defaultKeys() keyMap {
	var k keyMap
	for _, a := range keyActions {
		*a.field(&k) = bind(a.keys, a.helpKey, a.help)
	}
	return k
}

// action can ignore order, because validation gives each key at most one
// action.
func (k *keyMap) action(msg tea.KeyPressMsg) *keyAction {
	for i, a := range keyActions {
		if a.handle != nil && key.Matches(msg, *a.field(k)) {
			return &keyActions[i]
		}
	}
	return nil
}

type overlayKeyMap struct {
	Choose, Close, ToggleSearchMode key.Binding
}

var overlayKeys = overlayKeyMap{
	Choose:           key.NewBinding(key.WithKeys("enter")),
	Close:            key.NewBinding(key.WithKeys("esc")),
	ToggleSearchMode: key.NewBinding(key.WithKeys("tab")),
}

// listKeys move the cursor in each list, also if the config moves the keys
// of the code.
var listKeys = keyMap{
	Down:     key.NewBinding(key.WithKeys("down", "ctrl+n", "ctrl+j")),
	Up:       key.NewBinding(key.WithKeys("up", "ctrl+p", "ctrl+k")),
	PageDown: key.NewBinding(key.WithKeys("pgdown")),
	PageUp:   key.NewBinding(key.WithKeys("pgup")),
	HalfDown: key.NewBinding(key.WithKeys("ctrl+d")),
	HalfUp:   key.NewBinding(key.WithKeys("ctrl+u")),
	Top:      key.NewBinding(key.WithKeys("home")),
	Bottom:   key.NewBinding(key.WithKeys("end")),
}

func (k *keyMap) moveKeys() []key.Binding {
	return []key.Binding{k.Down, k.Up, k.PageDown, k.PageUp, k.HalfDown, k.HalfUp, k.Top, k.Bottom}
}

type binding struct {
	name string
	keys []string
	key  *key.Binding
}

func (k *keyMap) bindings(c keybindings) []binding {
	var bs []binding
	for _, a := range keyActions {
		if a.name == "" {
			continue
		}
		bs = append(bs, binding{a.name, c[a.name], a.field(k)})
	}
	return bs
}

// applyConfig requires that c has passed validation.
func (k *keyMap) applyConfig(c keybindings) {
	changed := map[*key.Binding]bool{}
	for _, b := range k.bindings(c) {
		if len(b.keys) == 0 {
			continue
		}
		keys := make([]string, len(b.keys))
		for i, s := range b.keys {
			keys[i], _ = keyName(s)
		}
		b.key.SetKeys(keys...)
		b.key.SetHelp(firstKey(*b.key), b.key.Help().Desc)
		changed[b.key] = true
	}
	for _, b := range k.yielding(changed) {
		b.Unbind()
		changed[b] = true
	}
	for _, group := range k.pairs() {
		if !slices.ContainsFunc(group, func(b *key.Binding) bool { return changed[b] }) {
			continue
		}
		var names []string
		for _, b := range group {
			if name := firstKey(*b); name != "" {
				names = append(names, name)
			}
		}
		group[0].SetHelp(strings.Join(names, "/"), group[0].Help().Desc)
	}
	// One key of this pair can yield, and the other one still works.
	switch {
	case len(k.Bottom.Keys()) == 0:
		k.Top.SetHelp(firstKey(k.Top), "top")
	case len(k.Top.Keys()) == 0:
		k.Bottom.SetHelp(firstKey(k.Bottom), "bottom")
	}
}

// yielding returns the bindings that give up their default keys, because the
// config binds one of those keys to an action in changed.
func (k *keyMap) yielding(changed map[*key.Binding]bool) []*key.Binding {
	taken := map[string]bool{}
	for b := range changed {
		for _, name := range b.Keys() {
			taken[name] = true
		}
	}
	var out []*key.Binding
	for _, a := range keyActions {
		b := a.field(k)
		if a.yields && !changed[b] && slices.ContainsFunc(b.Keys(), func(name string) bool { return taken[name] }) {
			out = append(out, b)
		}
	}
	return out
}

func (k *keyMap) pairs() [][]*key.Binding {
	return [][]*key.Binding{
		{&k.Down, &k.Up},
		{&k.PageUp, &k.PageDown},
		{&k.HalfDown, &k.HalfUp},
		{&k.Top, &k.Bottom},
		{&k.NextHunk, &k.PrevHunk},
		{&k.NextFile, &k.PrevFile},
		{&k.Collapse, &k.Expand},
		{&k.TabChanges, &k.TabAllFiles, &k.TabPR},
		{&k.NextComment, &k.PrevComment},
		{&k.NavigatorGrow, &k.NavigatorShrink},
	}
}

var namedKeys = []namedKey{
	{"left", "left", "←"},
	{"right", "right", "→"},
	{"up", "up", "↑"},
	{"down", "down", "↓"},
	{"pageup", "pgup", "PageUp"},
	{"pagedown", "pgdown", "PageDown"},
	{"home", "home", "Home"},
	{"end", "end", "End"},
	{"tab", "tab", "tab"},
}

// namedKey holds the setting name, bubbletea name and on-screen label.
type namedKey struct{ name, tea, label string }

func teaKey(name string) (mod string, k namedKey, ok bool) {
	mod, rest := cutModifier(name)
	i := slices.IndexFunc(namedKeys, func(nk namedKey) bool { return nk.tea == rest })
	if i < 0 {
		return mod, namedKey{}, false
	}
	return mod, namedKeys[i], true
}

// keyName is the inverse of [settingKeyName]. It also accepts the
// bubbletea names "pgup" and "pgdown".
func keyName(s string) (name string, ok bool) {
	mod, rest := cutModifier(s)
	named := func(k namedKey) bool { return rest == k.name || rest == k.tea }
	if i := slices.IndexFunc(namedKeys, named); i >= 0 {
		return mod + namedKeys[i].tea, true
	}
	r, size := utf8.DecodeRuneInString(rest)
	oneRune := size > 0 && size == len(rest) && r != utf8.RuneError
	if !oneRune || unicode.IsSpace(r) || ansi.StringWidth(rest) == 0 {
		return "", false
	}
	return s, true
}

func settingKeyName(name string) string {
	if mod, k, ok := teaKey(name); ok {
		return mod + k.name
	}
	return name
}

func cutModifier(s string) (mod, rest string) {
	for _, m := range []string{"ctrl+", "alt+"} {
		if r, ok := strings.CutPrefix(s, m); ok {
			return m, r
		}
	}
	return "", s
}

func keyNames() string {
	names := make([]string, len(namedKeys))
	for i, k := range namedKeys {
		names[i] = k.name
	}
	return strings.Join(names, ", ")
}

// usShifted is the shifted form of each key of the US layout that is not a
// letter. The kitty keyboard protocol names keys by that layout.
var usShifted = strings.NewReplacer(
	"`", "~", "1", "!", "2", "@", "3", "#", "4", "$", "5", "%", "6", "^", "7", "&",
	"8", "*", "9", "(", "0", ")", "-", "_", "=", "+", "[", "{", "]", "}", `\`, "|",
	";", ":", "'", `"`, ",", "<", ".", ">", "/", "?",
)

// layoutKey reads a letter of a non-Latin layout, such as й of a Ukrainian
// one, as the key in its place on a US layout, so that each shortcut works
// on each layout. The terminal reports that key with the kitty keyboard
// protocol. A key that types text into an input stays as it is.
func layoutKey(msg tea.KeyPressMsg, typing bool) tea.KeyPressMsg {
	base := msg.BaseCode
	if base == 0 || base > unicode.MaxASCII || msg.Code <= unicode.MaxASCII ||
		!unicode.IsLetter(msg.Code) || typing && msg.Text != "" {
		return msg
	}
	shifted := unicode.ToUpper(base)
	if !unicode.IsLetter(base) {
		shifted, _ = utf8.DecodeRuneInString(usShifted.Replace(string(base)))
	}
	msg.Code, msg.ShiftedCode = base, shifted
	if msg.Text != "" {
		msg.Text = string(base)
		if msg.Mod.Contains(tea.ModShift) {
			msg.Text = string(shifted)
		}
	}
	return msg
}

// settingKey names a key as the settings do. With ctrl or alt, the terminal
// sends alt+shift+e for alt+E. Only a letter has a known shifted form if the
// terminal does not report it.
func settingKey(msg tea.KeyPressMsg) tea.KeyPressMsg {
	shifted := cmp.Or(msg.ShiftedCode, unicode.ToUpper(msg.Code))
	if msg.Mod.Contains(tea.ModShift) && shifted != msg.Code {
		msg.Code, msg.Mod = shifted, msg.Mod&^tea.ModShift
	}
	return msg
}

type helpKeys struct {
	keys                 keyMap
	mode                 mode
	tab                  tab
	hasFiles             bool // the file list is not empty
	hasLines             bool // the pane has a line that takes a comment
	hasComments          bool
	hasPR                bool
	canSplit             bool
	listFocused          bool
	selecting            bool
	cursorOnFold         bool
	cursorInExpandedFold bool
	crossStep            int // 0 if no jump to another file is pending
}

type keyPart struct {
	text string
	fn   uiAction
}

type footerHint struct {
	keys []keyPart // joined with "/"
	desc string
}

func (f footerHint) keyText() string {
	if len(f.keys) == 1 {
		return f.keys[0].text
	}
	parts := make([]string, len(f.keys))
	for i, k := range f.keys {
		parts[i] = k.text
	}
	return strings.Join(parts, "/")
}

// shortHints returns the typed clickable hints shown in the footer. It omits
// keys that do nothing now.
func (h helpKeys) shortHints() []footerHint {
	k := h.keys
	single := func(b key.Binding, desc string, fn uiAction) footerHint {
		if len(b.Keys()) == 0 {
			return footerHint{}
		}
		kt := firstKey(b)
		if desc == "" {
			desc = b.Help().Desc
		}
		if kt == "" || desc == "" {
			return footerHint{}
		}
		return footerHint{keys: []keyPart{{text: kt, fn: fn}}, desc: desc}
	}
	type hintPart struct {
		b  key.Binding
		fn uiAction
	}
	multi := func(desc string, parts ...hintPart) footerHint {
		var ks []keyPart
		for _, p := range parts {
			if len(p.b.Keys()) == 0 {
				continue
			}
			if kt := firstKey(p.b); kt != "" {
				ks = append(ks, keyPart{text: kt, fn: p.fn})
			}
		}
		if len(ks) == 0 || desc == "" {
			return footerHint{}
		}
		return footerHint{keys: ks, desc: desc}
	}
	add := func(out *[]footerHint, ok bool, f footerHint) {
		if ok && len(f.keys) > 0 && f.desc != "" {
			*out = append(*out, f)
		}
	}

	var out []footerHint
	keysHint := single(k.Keys, "", (*model).onKeys)
	focusHint := single(k.Focus, "go to the code", (*model).onFocus)
	commentHint := single(k.Comment, "", (*model).onComment)
	sendHint := single(k.Send, "", (*model).startSend)
	quitHint := single(k.Quit, "", nil) // intentionally inert on click
	nextHunkHint := multi(k.NextHunk.Help().Desc,
		hintPart{k.NextHunk, (*model).onNextHunk},
		hintPart{k.PrevHunk, (*model).onPrevHunk},
	)
	nextFileHint := multi(k.NextFile.Help().Desc,
		hintPart{k.NextFile, (*model).onNextFile},
		hintPart{k.PrevFile, (*model).onPrevFile},
	)
	splitHint := single(k.Split, "", (*model).onSplit)
	openPRHint := single(k.OpenPR, "", (*model).onOpenPR)
	tabsHint := multi(k.TabChanges.Help().Desc,
		hintPart{k.TabChanges, (*model).onTabChanges},
		hintPart{k.TabAllFiles, (*model).onTabAllFiles},
		hintPart{k.TabPR, (*model).onTabPR},
	)
	moveHint := multi(k.Down.Help().Desc,
		hintPart{k.Down, nil},
		hintPart{k.Up, nil},
	)

	canComment := h.hasLines && !h.listFocused
	canHunk := h.tab == tabChanges && h.hasFiles

	switch {
	case h.mode == modeComment:
		add(&out, true, single(k.SaveComment, "", func(m *model) tea.Cmd { m.saveCommentDraft(); return nil }))
		add(&out, true, single(k.InsertNewline, "", func(m *model) tea.Cmd {
			m.commentInput.InsertRune('\n')
			m.commentInput, _ = m.commentInput.Update(nil)
			m.scrollToCursor()
			return nil
		}))
		add(&out, true, single(k.Cancel, "", func(m *model) tea.Cmd { m.cancelCommentDraft(); return nil }))
	case h.crossStep != 0:
		step := h.crossStep
		b, label, stepFn := k.NextHunk, "next file", (*model).onNextHunk
		if step < 0 {
			b, label, stepFn = k.PrevHunk, "prev file", (*model).onPrevHunk
		}
		armed := func(m *model) tea.Cmd {
			m.crossStep = step
			return stepFn(m)
		}
		// The hint has the place of nextHunkHint in the default case, so that
		// the next click on it does not hit another hint.
		add(&out, true, keysHint)
		add(&out, h.listFocused, focusHint)
		add(&out, canComment, commentHint)
		add(&out, h.hasComments, sendHint)
		add(&out, canHunk, single(b, label, armed))
		add(&out, true, quitHint)
	case h.selecting:
		add(&out, true, keysHint)
		add(&out, h.listFocused, focusHint)
		add(&out, canComment, commentHint)
		add(&out, true, multi("extend",
			hintPart{k.Down, nil},
			hintPart{k.Up, nil},
		))
		add(&out, true, single(k.Cancel, "clear", (*model).onCancel))
	case h.tab == tabPR:
		add(&out, true, keysHint)
		add(&out, true, moveHint)
		add(&out, h.hasPR, openPRHint)
		add(&out, true, single(k.Refresh, "", (*model).onRefresh))
		add(&out, true, tabsHint)
		add(&out, true, quitHint)
	case h.cursorOnFold:
		add(&out, true, keysHint)
		add(&out, true, single(k.Expand, "expand fold", (*model).onExpand))
		add(&out, h.hasComments, sendHint)
		add(&out, canHunk, nextHunkHint)
		add(&out, true, quitHint)
	case h.cursorInExpandedFold:
		add(&out, true, keysHint)
		add(&out, true, single(k.Collapse, "collapse fold", (*model).onCollapse))
		add(&out, canComment, commentHint)
		add(&out, h.hasComments, sendHint)
		add(&out, canHunk, nextHunkHint)
		add(&out, true, quitHint)
	default:
		add(&out, true, keysHint)
		add(&out, h.listFocused, focusHint)
		add(&out, canComment, commentHint)
		add(&out, h.hasComments, sendHint)
		add(&out, canHunk, nextHunkHint)
		add(&out, h.hasFiles, nextFileHint)
		add(&out, h.canSplit, splitHint)
		add(&out, true, quitHint)
	}
	return out
}

// helpGap is also the gap between scopes in the header.
const helpGap = "  "

func firstKey(b key.Binding) string {
	ks := b.Keys()
	if len(ks) == 0 {
		return ""
	}
	if mod, k, ok := teaKey(ks[0]); ok {
		return mod + k.label
	}
	return ks[0]
}
