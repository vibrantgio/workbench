package main

import (
	"fmt"
	"image"
	stdcolor "image/color"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/theme/brand"
	"github.com/vibrantgio/theme/imagecolor"
	"github.com/vibrantgio/theme/tokens"
)

type Model struct {
	// It is nil until an image loads.
	Preview *image.NRGBA
	Name    string
	// They are ordered most prominent first.
	Candidates []imagecolor.Candidate
	// It indexes Candidates. It is 0 on a fresh extraction, so the leading colour
	// is the one a drop lands on.
	Selected int
	From     Choice
	// Text is what was written into the field. It is kept beside the colour
	// because a field being typed into holds runs that are not yet a colour, and
	// the caption says so.
	Typed    stdcolor.NRGBA
	Text     string
	DragOver bool
	// It is FollowOS until the switch at the top of the window is pressed, and the
	// window's own answer from then on: the two appearances of one theme are two
	// sets of choices, and a person settling a theme has to reach both without
	// waiting for the desktop to change its mind.
	Scheme Scheme
	// It is empty when the last thing worked.
	Problem string
	// It is resolved once at startup. It is empty when this machine has no config
	// directory to put it in, which is the one way keeping can fail before it is
	// tried.
	KeepPath string
	// It is kept current from the appearance stream, so what is offered is the
	// setting in force rather than the one in force when the window opened. A
	// zero alpha means this platform reports none.
	Platform stdcolor.NRGBA
	// Every keep that succeeds replaces it, so the window can say whether what is
	// on screen is what would come back. A zero alpha means no colour is kept.
	Kept        stdcolor.NRGBA
	KeptFollows bool
	// They are in the order the chooser lists them.
	Styles []StyleOption
	// They index Styles. There are two because a style is fitted to a background,
	// so the two appearances of one theme are two choices. The appearance switch
	// moves neither.
	LightAt, DarkAt int
	// They sit beside Kept because the keep affordance confirms when everything
	// on screen is what is on disk, and the styles are part of everything.
	KeptStyles highlight.StylePair
	// Empty is Roboto Mono, the default; the one other name this window applies
	// is "JetBrains Mono".
	Mono string
	// Empty is Roboto Mono.
	KeptMono string
	// It indexes [tabTitles]; the zero value is the Colours tab.
	Tab        int
	DialogOpen bool
}

// Where a style came from changes nothing about how it is used; it is shown
// because it is the difference between a name somebody recognises and one
// they put there themselves.
type StyleOption struct {
	Name  string
	Added bool
	// Light and Dark are measured off the style's own background rather than read
	// off its name, once, when the list is built: the answer cannot change while
	// the window is open. A style fitted to no background of its own carries both.
	Light bool
	Dark  bool
}

func (o StyleOption) Suits(dark bool) bool {
	if dark {
		return o.Dark
	}
	return o.Light
}

func (m Model) StyleAt(dark bool) int {
	if dark {
		return m.DarkAt
	}
	return m.LightAt
}

// An index out of range falls back to the highlighter's own default for that
// appearance, because there is always a style.
func (m Model) Style(dark bool) string {
	at := m.StyleAt(dark)
	if at < 0 || at >= len(m.Styles) {
		return highlight.DefaultStyles().Style(dark)
	}
	return m.Styles[at].Name
}

func (m Model) AppliedStyles() highlight.StylePair {
	return highlight.StylePair{Light: m.Style(false), Dark: m.Style(true)}
}

// The applied style is always among them. Each appearance has its own choice,
// picked from its own list, so the list a person is looking at always holds
// the name their code is coloured with. Which half is listed is one state and
// not a second control: a filter with a switch of its own could be set to
// disagree with the appearance on screen.
func (m Model) VisibleStyles(dark bool) []int {
	out := make([]int, 0, len(m.Styles))
	for i, b := range m.Styles {
		if b.Suits(dark) {
			out = append(out, i)
		}
	}
	return out
}

func (m Model) AppliedMono() string {
	if m.Mono == tokens.CodeFaceJetBrains {
		return tokens.CodeFaceJetBrains
	}
	return tokens.CodeFaceRoboto
}

// Empty is how the file spells the default, so a file without the key and a
// file that chose Roboto Mono come back the same way.
func (m Model) keepMono() string {
	if m.AppliedMono() == tokens.CodeFaceJetBrains {
		return tokens.CodeFaceJetBrains
	}
	return ""
}

// Separators are left out of the comparison: an underscore sorts under every
// letter, so a name that carries one would land ahead of every name that
// continues with a letter past that point. The raw name breaks the tie, which
// keeps the order total and the list the same list on every machine.
func styleNames() []string {
	names := highlight.Styles()
	slices.SortStableFunc(names, func(a, b string) int {
		if c := strings.Compare(lookupKey(a), lookupKey(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	return names
}

func lookupKey(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range strings.ToLower(name) {
		if r != '-' && r != '_' && r != ' ' && r != '.' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func styleOptions() []StyleOption {
	names := styleNames()
	out := make([]StyleOption, len(names))
	for i, n := range names {
		out[i] = StyleOption{
			Name:  n,
			Added: highlight.Loaded(n),
			Light: highlight.StyleSuits(n, false),
			Dark:  highlight.StyleSuits(n, true),
		}
	}
	return out
}

// It falls back to the position of the appearance's own default rather than
// to zero: position zero is whatever sorted first, which is a style nobody
// chose.
func styleIndex(styles []StyleOption, name string, dark bool) int {
	for i, b := range styles {
		if b.Name == name {
			return i
		}
	}
	fallback := highlight.DefaultStyles().Style(dark)
	for i, b := range styles {
		if b.Name == fallback {
			return i
		}
	}
	return 0
}

// When more than one file did not load, the sentence names the first and
// counts the rest, because the caption is a line and not a log.
func skippedSentence(skipped []highlight.Skipped) string {
	if len(skipped) == 1 {
		return "style not loaded — " + skipped[0].String()
	}
	return fmt.Sprintf("%d styles not loaded — %s, and %d more",
		len(skipped), skipped[0], len(skipped)-1)
}

type Choice int

const (
	FromPlatform Choice = iota
	FromImage
	FromHex
)

func (m Model) Follows() bool { return m.From == FromPlatform }

// A platform reporting no accent, an empty field and a picture that offered
// nothing all report no colour, and the window previews the platform's set
// untouched.
func (m Model) Color() (stdcolor.NRGBA, bool) {
	switch m.From {
	case FromImage:
		if m.Selected < 0 || m.Selected >= len(m.Candidates) {
			return stdcolor.NRGBA{}, false
		}
		return m.Candidates[m.Selected].Color, true
	case FromHex:
		return m.Typed, m.Typed.A != 0
	}
	return m.Platform, m.Platform.A != 0
}

type Scheme int

const (
	FollowOS Scheme = iota
	// ShowLight and ShowDark hold for as long as the window is open.
	ShowLight
	ShowDark
)

// live is the platform set the window itself is drawn in.
func (m Model) Dark(live tokens.PlatformColors) bool {
	switch m.Scheme {
	case ShowLight:
		return false
	case ShowDark:
		return true
	}
	return isDark(live)
}

// Both members of the pair count, including the one the appearance on screen
// is not showing: the file holds the pair, so a style picked under the moon
// and then left behind a flip to the sun is still an unkept change.
func (m Model) IsKept() bool {
	if m.KeptStyles != m.AppliedStyles() || m.KeptMono != m.keepMono() {
		return false
	}
	if m.Follows() {
		// The file holds no colour to compare, so what is compared is the
		// one thing it does hold: that it follows too.
		return m.KeptFollows
	}
	col, ok := m.Color()
	return ok && m.Kept.A != 0 && m.Kept == col
}

// A machine with no config directory to write to is not a reason to refuse to
// start: the path stays empty, the window works, and the one thing it cannot
// do says so when it is asked.
func Init() (Model, mvu.Command) {
	m := Model{}
	// The styles folder is read once, before the first frame: reading it later
	// would mean a chooser that grows a row while somebody is reading it. A file in
	// it that will not parse is named in the caption rather than thrown: the other
	// styles loaded, and the window is still worth looking at.
	if dir, err := brand.StylesDir(); err == nil {
		if _, skipped := highlight.LoadDir(dir); len(skipped) > 0 {
			m.Problem = skippedSentence(skipped)
		}
	}
	m.Styles = styleOptions()
	kept := brand.Brand{}
	if path, err := brand.Path(); err == nil {
		m.KeepPath = path
		kept = brand.KeptFrom(path)
	}
	m = m.adoptKept(kept)
	if kept.Chosen() {
		// A window opens on the colour that was kept, so the first frame
		// previews the theme every other application already applies.
		m.From, m.Typed, m.Text = FromHex, kept.ThemeColor, hexOf(kept.ThemeColor)
	}
	if len(os.Args) > 1 {
		return m, LoadImage(os.Args[1])
	}
	return m, mvu.DoNothing()
}

// A style name nothing resolves opens the window on the default rather than
// on whatever sorted first, because the default is what everything else
// showing that file's theme will use. So does a name fitted to the appearance
// it is not kept for.
func (m Model) adoptKept(kept brand.Brand) Model {
	m.Kept, m.KeptFollows = kept.ThemeColor, kept.FollowSystem
	m.KeptStyles = highlight.StylesOrDefault(kept.Style.Names())
	m.LightAt = styleIndex(m.Styles, m.KeptStyles.Light, false)
	m.DarkAt = styleIndex(m.Styles, m.KeptStyles.Dark, true)
	m.Mono = ""
	if kept.Mono == tokens.CodeFaceJetBrains {
		m.Mono = tokens.CodeFaceJetBrains
	}
	m.KeptMono = m.Mono
	return m
}

// It is provenance and nothing reads it back as input, so it says the picture
// where there is one and nothing at all where the colour was written by hand.
func (m Model) KeepSource() string {
	if m.From == FromImage {
		return m.Name
	}
	return ""
}

// Anything else is not yet a colour and comes back false: a field halfway
// through being typed into is the ordinary state, not an error.
func parseHex(s string) (stdcolor.NRGBA, bool) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(h) != 6 {
		return stdcolor.NRGBA{}, false
	}
	v, err := strconv.ParseUint(h, 16, 32)
	if err != nil {
		return stdcolor.NRGBA{}, false
	}
	return stdcolor.NRGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 0xff}, true
}

func shortName(path string) string {
	if path == "" {
		return ""
	}
	return filepath.Base(path)
}
