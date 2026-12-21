package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/vibrantgio/markdown"
)

// The fallback source for installs that run outside a checkout.
const guideCanonicalURL = "https://raw.githubusercontent.com/vibrantgio/workbench/master/llms.txt"

// The app normally runs with the sitedocs directory as its working directory
// (../llms.txt), but a `go run ./sitedocs` from the workbench root lands on
// ./llms.txt.
func guidePaths() []string {
	return []string{"../llms.txt", "llms.txt"}
}

const guideUnavailableLine = "Guide Could Not Be Loaded"

func guideUnavailableDescription(path string) string {
	return "The guide was looked for at " + path + "."
}

// The system's own text saying why the last attempt failed goes to the log
// and nowhere else.
type guideFailure struct {
	Path string
	Err  string
}

// With neither source answering it returns no source and the failure the
// column shows.
func loadGuide() ([]byte, *guideFailure) {
	return loadGuideFrom(guidePaths(), fetchGuide)
}

// A nil fetch skips the network leg, which is how tests guarantee no request
// is ever made.
//
// The cause of a failed read is written to the log here, with the location,
// because it is the only place that holds both and because the window never
// shows it.
func loadGuideFrom(paths []string, fetch func() ([]byte, error)) ([]byte, *guideFailure) {
	cause := "no source to read"
	for _, p := range paths {
		b, err := os.ReadFile(p)
		switch {
		case err != nil:
			cause = err.Error()
		case len(b) == 0:
			cause = fmt.Sprintf("read %s: the file is empty", p)
		default:
			return b, nil
		}
	}
	if fetch != nil {
		b, err := fetch()
		switch {
		case err != nil:
			cause = err.Error()
		case len(b) == 0:
			cause = fmt.Sprintf("fetch %s: the response is empty", guideCanonicalURL)
		default:
			return b, nil
		}
	}
	fail := &guideFailure{Path: guideLocation(paths), Err: cause}
	fmt.Fprintf(os.Stderr, "sitedocs: the guide at %s could not be loaded: %s\n", fail.Path, fail.Err)
	return nil, fail
}

// The location is resolved against the process's own directory so the
// reader is told a place rather than a relative step. With no candidate path
// the canonical URL is the only location there is.
func guideLocation(paths []string) string {
	if len(paths) == 0 {
		return guideCanonicalURL
	}
	if abs, err := filepath.Abs(paths[0]); err == nil {
		return abs
	}
	return paths[0]
}

// The bytes live in process memory for the app's lifetime; nothing is cached
// to disk.
func fetchGuide() ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(guideCanonicalURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch %s: %s", guideCanonicalURL, resp.Status)
	}
	return io.ReadAll(resp.Body)
}

// Deeper headings do not enter the outline, and the lone # title is skipped:
// the document itself is the root.
type outlineEntry struct {
	Title    string
	Block    int
	Children []outlineEntry
}

// The entries come from the document's actual headings, never a hardcoded
// list, so the tree follows the file wherever it goes. A ### before the first
// ## has no parent row to disclose under and is dropped.
func guideOutline(blocks []markdown.Block) []outlineEntry {
	var out []outlineEntry
	for i, b := range blocks {
		h, ok := b.(*markdown.Heading)
		if !ok {
			continue
		}
		switch h.Level {
		case 2:
			out = append(out, outlineEntry{Title: headingText(h), Block: i})
		case 3:
			if len(out) == 0 {
				continue
			}
			last := &out[len(out)-1]
			last.Children = append(last.Children, outlineEntry{Title: headingText(h), Block: i})
		}
	}
	return out
}

func headingText(h *markdown.Heading) string {
	var sb strings.Builder
	for _, s := range h.Spans {
		sb.WriteString(s.Text)
	}
	return strings.TrimSpace(sb.String())
}
