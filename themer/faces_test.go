package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gioui.org/font"

	"github.com/vibrantgio/theme/brand"
	"github.com/vibrantgio/theme/tokens"
)

// It applies the named code face the way a click on that row does.
func pickMono(m Model, name string) Model {
	return ReduceModel(m, SelectMono{Name: name})
}

func TestTheGroupOffersExactlyTwoFaces(t *testing.T) {
	if len(codeFaces) != 2 {
		t.Fatalf("the group offers %d names, want exactly two", len(codeFaces))
	}
	if codeFaces[0] != tokens.CodeFaceRoboto || codeFaces[1] != tokens.CodeFaceJetBrains {
		t.Errorf("the group offers %v, want Roboto Mono then JetBrains Mono", codeFaces)
	}
}

// The test counts the preview's box alone, so the marked row moving cannot
// pass for a restyle.
func TestChoosingACodeFaceRestylesTheSample(t *testing.T) {
	m := onCode(judging())
	first := pageWith(t, m, tokens.PlatformLight, settled(false))
	second := pageWith(t, pickMono(m, tokens.CodeFaceJetBrains), tokens.PlatformLight, settled(false))
	if n := movedIn(first, second, previewRect()); n == 0 {
		t.Error("switching the code face changed no pixel of the sample — the fence is not following the choice")
	} else {
		t.Logf("switching the face moved %d pixels of the sample", n)
	}
}

func TestTheTwoFacesMarkTheChosenName(t *testing.T) {
	want := PaletteFrom(tokens.PlatformLight).Selection
	for i, name := range codeFaces {
		img := pageWith(t, pickMono(onCode(judging()), name), tokens.PlatformLight, settled(false))
		mine := img.RGBAAt(faceMarkX(i), faceRowY())
		other := img.RGBAAt(faceMarkX(1-i), faceRowY())
		if mine == other {
			t.Errorf("with %q chosen its row is drawn exactly like the other — nothing marks the choice", name)
		}
		if !is(mine, want) {
			t.Errorf("the chosen row %q drew %v, want the platform's selection %v", name, mine, want)
		}
	}
}

func TestTheCodeFaceMovesTheShaperAndNotTheSample(t *testing.T) {
	th := themed{col: tokens.PlatformLight, typo: tokens.DefaultTypography, pinned: true}
	roboto, one := th.codeType(pickMono(onCode(judging()), tokens.CodeFaceRoboto))
	jetbrains, two := th.codeType(pickMono(onCode(judging()), tokens.CodeFaceJetBrains))
	if roboto.Code.Typeface != tokens.CodeFaceRoboto || jetbrains.Code.Typeface != tokens.CodeFaceJetBrains {
		t.Fatalf("the two faces resolved to %q and %q", roboto.Code.Typeface, jetbrains.Code.Typeface)
	}
	if one == two {
		t.Error("both faces shape through one shaper — the JetBrains collection is not being reached")
	}
	code := newCodeState()
	block := code.block
	pageWith(t, pickMono(onCode(judging()), tokens.CodeFaceJetBrains), tokens.PlatformLight, code)
	if code.block != block {
		t.Error("choosing a code face rebuilt the preview — the file was parsed again")
	}
}

func TestTheWindowOpensOnTheKeptMono(t *testing.T) {
	m := withStyles()
	for _, tc := range []struct {
		name string
		kept string
		want string
	}{
		{"JetBrains Mono", tokens.CodeFaceJetBrains, tokens.CodeFaceJetBrains},
		{"Roboto Mono written out", tokens.CodeFaceRoboto, tokens.CodeFaceRoboto},
		{"nothing kept", "", tokens.CodeFaceRoboto},
		{"a name nobody ships", "Comic Sans", tokens.CodeFaceRoboto},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := m.adoptKept(brand.Brand{ThemeColor: sceneAccent, Mono: tc.kept})
			if got.AppliedMono() != tc.want {
				t.Errorf("opened on %q, want %q", got.AppliedMono(), tc.want)
			}
		})
	}
}

func TestKeepingWritesTheMonoBesideTheColour(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	m := ReduceModel(onCode(judging()), HexTyped{Text: "#e8112d"})
	m.KeepPath = path
	m = pickMono(m, tokens.CodeFaceJetBrains)
	m = keep(t, m)
	kept := brand.KeptFrom(path)
	if kept.Mono != tokens.CodeFaceJetBrains {
		t.Errorf("the file holds mono %q, want JetBrains Mono", kept.Mono)
	}
	if !m.IsKept() {
		t.Error("the window does not report the kept choice as kept")
	}
	if back := withStyles().adoptKept(kept); back.AppliedMono() != tokens.CodeFaceJetBrains {
		t.Errorf("a window opening on the kept file landed on %q", back.AppliedMono())
	}

	m = pickMono(m, tokens.CodeFaceRoboto)
	if m.IsKept() {
		t.Error("choosing Roboto Mono left the window claiming the theme on screen was kept")
	}
	m = keep(t, m)
	kept = brand.KeptFrom(path)
	if kept.Mono != "" {
		t.Errorf("Roboto Mono wrote mono %q, want empty", kept.Mono)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if strings.Contains(string(raw), `"mono"`) {
		t.Errorf("Roboto Mono left a mono key in the file:\n%s", raw)
	}
	if withStyles().adoptKept(kept).AppliedMono() != tokens.CodeFaceRoboto {
		t.Error("a file without the key did not open on Roboto Mono")
	}
}

func TestAnUnknownMonoInTheFileIsRobotoMono(t *testing.T) {
	path := filepath.Join(t.TempDir(), "theme.json")
	if err := brand.SaveTo(path, brand.Brand{ThemeColor: sceneAccent, Mono: "Comic Sans"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if got := withStyles().adoptKept(brand.KeptFrom(path)); got.AppliedMono() != tokens.CodeFaceRoboto {
		t.Errorf("opened on %q, want Roboto Mono", got.AppliedMono())
	}
}

func keep(t *testing.T, m Model) Model {
	t.Helper()
	_, cmd := Update(m, KeepColor{})
	msg, err := cmd.First()
	if err != nil {
		t.Fatalf("the keep command failed: %v", err)
	}
	return ReduceModel(m, msg)
}

// It starts each of the shaper's keys for Roboto Regular upright at a stem
// weight. It is not a typeface: no list offers it and no text on screen
// names it.
const widenedFace = "Roboto Stem"

// No string the window's code holds names the widened face, so no text on
// screen can.
func TestTheWidenedFaceIsNeverOfferedOrShown(t *testing.T) {
	light := tokens.PlatformLight
	if got := tokens.StemFont(font.Font{Typeface: "Roboto"}, 13, light.Label, light.WindowBackground).Typeface; !strings.HasPrefix(string(got), widenedFace) {
		t.Fatalf("the label colour at 13 pt draws in %q, want a widened face %q", got, widenedFace)
	}
	for _, name := range codeFaces {
		if strings.Contains(name, widenedFace) {
			t.Errorf("the code face group offers %q", name)
		}
	}
	for _, name := range codeFaces {
		typ := tokens.CodeFace(name)
		for _, f := range typ.Faces {
			if strings.HasPrefix(string(f.Font.Typeface), widenedFace) {
				t.Errorf("the %s typography lists the widened face among its faces", name)
			}
		}
		roles := reflect.ValueOf(typ)
		for i := range roles.NumField() {
			if !roles.Type().Field(i).IsExported() {
				continue
			}
			if style, ok := roles.Field(i).Interface().(tokens.TextStyle); ok && strings.HasPrefix(style.Typeface, widenedFace) {
				t.Errorf("the %s typography sets its %s role in the widened face", name, roles.Type().Field(i).Name)
			}
		}
	}

	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, path := range files {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if ok && lit.Kind == token.STRING && strings.Contains(lit.Value, widenedFace) {
				t.Errorf("%s holds the string %s", fset.Position(lit.Pos()), lit.Value)
			}
			return true
		})
	}
}
