package main

import (
	"testing"

	"github.com/vibrantgio/markdown"
)

func parseBody(body string) []markdown.Block {
	return degrade(markdown.Parse([]byte(body)))
}

func paragraph(t *testing.T, b markdown.Block) *markdown.Paragraph {
	t.Helper()
	p, ok := b.(*markdown.Paragraph)
	if !ok {
		t.Fatalf("block is %T, want *markdown.Paragraph", b)
	}
	return p
}

func TestInlineStylesParagraph(t *testing.T) {
	blocks := parseBody("Use **bold**, *italic*, `code`, [a link](https://gioui.org) and ~~gone~~.")
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	spans := paragraph(t, blocks[0]).Spans

	find := func(text string) markdown.Span {
		for _, s := range spans {
			if s.Text == text {
				return s
			}
		}
		t.Fatalf("no span %q in %#v", text, spans)
		return markdown.Span{}
	}
	if s := find("bold"); !s.Bold {
		t.Errorf("bold span = %+v, want Bold", s)
	}
	if s := find("italic"); !s.Italic {
		t.Errorf("italic span = %+v, want Italic", s)
	}
	if s := find("code"); !s.Code {
		t.Errorf("code span = %+v, want Code", s)
	}
	if s := find("a link"); s.URL != "https://gioui.org" {
		t.Errorf("link span URL = %q, want https://gioui.org", s.URL)
	}
	if s := find("gone"); !s.Strikethrough {
		t.Errorf("strikethrough span = %+v, want Strikethrough", s)
	}
}

func TestCodeFencePassesThrough(t *testing.T) {
	blocks := parseBody("Try this:\n\n```go\nfunc main() {}\n```\n")
	if len(blocks) != 2 {
		t.Fatalf("got %d blocks, want 2 (paragraph + code block)", len(blocks))
	}
	cb, ok := blocks[1].(*markdown.CodeBlock)
	if !ok {
		t.Fatalf("second block is %T, want *markdown.CodeBlock", blocks[1])
	}
	if cb.Language != "go" || cb.Code != "func main() {}" {
		t.Errorf("code block = %+v, want language go with the fence body", cb)
	}
}

func TestBlockquoteDegradesToParagraph(t *testing.T) {
	blocks := parseBody("> quoted **wisdom** here\n")
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	spans := paragraph(t, blocks[0]).Spans
	bold := false
	for _, s := range spans {
		if s.Text == "wisdom" && s.Bold {
			bold = true
		}
	}
	if !bold {
		t.Errorf("degraded quote spans %#v lost the bold run", spans)
	}
}

func TestBlocksDegradeToParagraphs(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		wantFirst  string // first span text of the first block
		wantBlocks int
	}{
		{"heading", "# Title\n", "Title", 1},
		{"table", "| a | b |\n|---|---|\n| c | d |\n", "a", 2},
		{"rule", "---\n", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blocks := parseBody(tc.body)
			if len(blocks) != tc.wantBlocks {
				t.Fatalf("got %d blocks, want %d", len(blocks), tc.wantBlocks)
			}
			for _, b := range blocks {
				if _, ok := b.(*markdown.Paragraph); !ok {
					t.Fatalf("degraded block is %T, want *markdown.Paragraph", b)
				}
			}
			if tc.wantBlocks == 0 {
				return
			}
			spans := paragraph(t, blocks[0]).Spans
			if len(spans) == 0 || spans[0].Text != tc.wantFirst {
				t.Errorf("first span = %#v, want text %q", spans, tc.wantFirst)
			}
		})
	}
}

func TestImagePassesThrough(t *testing.T) {
	blocks := parseBody("![OpenAI](openai.svg)\n")
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1", len(blocks))
	}
	img, ok := blocks[0].(*markdown.Image)
	if !ok {
		t.Fatalf("degraded block is %T, want *markdown.Image", blocks[0])
	}
	if img.URL != "openai.svg" || img.Alt != "OpenAI" {
		t.Errorf("image = %q/%q, want openai.svg/OpenAI", img.URL, img.Alt)
	}
}

func TestBundledIconServes(t *testing.T) {
	w, err := mdImages.ImageWidget("openai.svg")
	if err != nil || w == nil {
		t.Fatalf("ImageWidget(openai.svg) = (%v, %v); want a layout.Widget", w, err)
	}
	if _, err := mdImages.ImageWidget("https://example.com/photo.png"); err == nil {
		t.Error("remote destination served; want an error so it falls back to alt text")
	}
}

func mdList(t *testing.T, b markdown.Block) *markdown.List {
	t.Helper()
	l, ok := b.(*markdown.List)
	if !ok {
		t.Fatalf("block is %T, want *markdown.List", b)
	}
	return l
}

func TestListsReachTheDocumentAsLists(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		wantOrder  bool
		wantStart  int
	}{
		{"bullet", "- alpha\n- beta\n", false, 0},
		{"ordered", "3. alpha\n4. beta\n", true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			blocks := parseBody(tc.body)
			if len(blocks) != 1 {
				t.Fatalf("got %d blocks, want 1 list", len(blocks))
			}
			l := mdList(t, blocks[0])
			if l.Ordered != tc.wantOrder || l.Start != tc.wantStart {
				t.Errorf("list = {Ordered:%v Start:%d}, want {Ordered:%v Start:%d}",
					l.Ordered, l.Start, tc.wantOrder, tc.wantStart)
			}
			if len(l.Items) != 2 {
				t.Fatalf("got %d items, want 2", len(l.Items))
			}
			for i, want := range []string{"alpha", "beta"} {
				item := l.Items[i]
				if len(item.Blocks) != 1 {
					t.Fatalf("item %d holds %d blocks, want 1", i, len(item.Blocks))
				}
				if spans := paragraph(t, item.Blocks[0]).Spans; len(spans) == 0 || spans[0].Text != want {
					t.Errorf("item %d spans = %#v, want %q with no marker text prefixed", i, spans, want)
				}
			}
		})
	}
}

func TestNestedListStaysNested(t *testing.T) {
	blocks := parseBody("- outer\n    - inner one\n    - inner two\n")
	if len(blocks) != 1 {
		t.Fatalf("got %d blocks, want 1 list", len(blocks))
	}
	outer := mdList(t, blocks[0])
	if len(outer.Items) != 1 {
		t.Fatalf("outer list holds %d items, want 1", len(outer.Items))
	}
	item := outer.Items[0]
	if len(item.Blocks) != 2 {
		t.Fatalf("outer item holds %d blocks, want 2 (paragraph + sublist)", len(item.Blocks))
	}
	if n := len(mdList(t, item.Blocks[1]).Items); n != 2 {
		t.Errorf("sublist holds %d items, want 2", n)
	}
}

func TestListItemContentStaysInTheSubset(t *testing.T) {
	blocks := parseBody("- # head\n")
	l := mdList(t, blocks[0])
	if len(l.Items) != 1 || len(l.Items[0].Blocks) != 1 {
		t.Fatalf("list = %#v, want one item holding one block", l)
	}
	b := l.Items[0].Blocks[0]
	if _, ok := b.(*markdown.Heading); ok {
		t.Fatalf("heading survived inside a list item; want it degraded")
	}
	if spans := paragraph(t, b).Spans; len(spans) == 0 || spans[0].Text != "head" {
		t.Errorf("degraded item spans = %#v, want the heading's inline run", spans)
	}
}

func TestTaskItemsKeepTheirCheckbox(t *testing.T) {
	l := mdList(t, parseBody("- [x] done\n- [ ] todo\n")[0])
	if len(l.Items) != 2 {
		t.Fatalf("got %d items, want 2", len(l.Items))
	}
	for i, want := range []bool{true, false} {
		if item := l.Items[i]; !item.Task || item.Checked != want {
			t.Errorf("item %d = {Task:%v Checked:%v}, want {Task:true Checked:%v}", i, item.Task, item.Checked, want)
		}
	}
}

func TestCitationsAutolink(t *testing.T) {
	msg := Message{
		Role:    RoleAssistant,
		Kind:    KindTurn,
		Content: "Go 1.26 is out.",
		Citations: []Citation{
			{URL: "https://go.dev/blog", Title: "The Go Blog"},
			{URL: "https://tip.golang.org", Title: "42"}, // numeric title drops
		},
	}
	blocks := degrade(markdown.Parse(messageSource(msg)))
	var links []markdown.Span
	var walk func([]markdown.Block)
	walk = func(blocks []markdown.Block) {
		for _, b := range blocks {
			switch b := b.(type) {
			case *markdown.Paragraph:
				for _, s := range b.Spans {
					if s.URL != "" {
						links = append(links, s)
					}
				}
			case *markdown.List:
				for _, item := range b.Items {
					walk(item.Blocks)
				}
			}
		}
	}
	walk(blocks)
	if len(links) != 2 {
		t.Fatalf("got %d link spans %#v, want 2", len(links), links)
	}
	if links[0].URL != "https://go.dev/blog" || links[1].URL != "https://tip.golang.org" {
		t.Errorf("link URLs = %q, %q; want the two citation URLs", links[0].URL, links[1].URL)
	}
}

// Link state must survive, so a stable answer keeps its Document pointer
// across emissions. The user's own turn is shown as the text they typed, so
// a prompt full of asterisks shows the asterisks they wrote rather than
// somebody's idea of bold.
func TestDocCacheReusesStableRows(t *testing.T) {
	cache := newDocCache()
	history := []Message{
		{Role: RoleUser, Kind: KindTurn, Content: "**question**"},
		{Role: RoleAssistant, Kind: KindArriving, Content: "answer so"},
	}
	first := cache.Rows(history)
	if first[0].Doc != nil {
		t.Error("the user's turn got a Document; it is shown as the text they typed")
	}
	if first[1].Doc == nil {
		t.Fatal("an arriving answer got no Document; it is the same document with less of it in")
	}

	history[1].Content = "answer so far"
	second := cache.Rows(history)
	if second[1].Doc == first[1].Doc {
		t.Error("grown answer kept its old Document; the body would render stale")
	}

	// The stream completes and the row settles; the text is the same, so
	// only the kind moved.
	settled := cache.Rows([]Message{history[0], history[1].Settled()})
	if settled[1].Doc == nil {
		t.Error("a settled answer got no Document")
	}
	if n := len(cache.docs); n != 1 {
		t.Errorf("cache holds %d documents, want 1 (only the answer is a document)", n)
	}

	// An answer with nothing in it yet is a plain label, because that row draws
	// the progress row instead.
	rows := cache.Rows([]Message{
		{Kind: KindNote, Content: "Searching…"},
		{Role: RoleAssistant, Kind: KindArriving},
	})
	if rows[0].Doc != nil {
		t.Error("note got a Document; want plain label")
	}
	if rows[1].Doc != nil {
		t.Error("an answer with nothing in it got a Document; the row waits instead")
	}
	if n := len(cache.docs); n != 0 {
		t.Errorf("cache holds %d documents after the switch, want 0", n)
	}
}
