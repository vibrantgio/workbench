package main

import (
	stdcolor "image/color"

	"github.com/vibrantgio/markdown"
	"github.com/vibrantgio/markdown/highlight"
	"github.com/vibrantgio/theme/tokens"
)

type codeState struct {
	styles *styleChooser
	faces  *faceChooser
	view   *codeView
	block  *markdown.CodeBlock
}

func newCodeState() *codeState {
	return &codeState{
		styles: newStyleChooser(),
		faces:  newFaceChooser(),
		view:   new(codeView),
		block:  previewBlock(),
	}
}

// Colour is no part of the parse: the block takes its style at layout time.
// So a change of highlighter style restyles the block already read and does
// not read it again. The file is parsed as the body of a Go fence, so the
// preview's code is the code a Go fence in a document holds, tabs expanded.
func previewBlock() *markdown.CodeBlock {
	for _, b := range markdown.Parse([]byte("```go\n" + PreviewSource + "```\n")) {
		if cb, ok := b.(*markdown.CodeBlock); ok {
			return cb
		}
	}
	return &markdown.CodeBlock{Language: "go", Code: PreviewSource}
}

// standsOn is the fill the preview's box is drawn on, so every name that
// carries alpha resolves against the fill under it.
func CodeStyle(c tokens.PlatformColors, typ tokens.Typography, standsOn stdcolor.NRGBA, styles highlight.StylePair) markdown.Style {
	st := markdown.FromTokens(c, typ, standsOn)
	highlight.ApplyPair(&st, styles, c)
	return st
}
