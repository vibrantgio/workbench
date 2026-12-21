package main

import (
	"strings"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/patterns/notifications"
	"github.com/vibrantgio/patterns/table"
)

type Model struct {
	feeds           []feedGroup
	selectedFeed    FeedID
	selectedArticle ArticleID
	currentPage     int
	sort            table.Sort
	openSections    map[int]bool
	selectedTab     int // detail pane tab: 0 Reader, 1 Raw, 2 Comments
	shareOpen       bool
	confirmDelete   FeedID // the rail row whose delete-confirm popover stands open
	query           string
	addFeedOpen     bool
	addFeedError    bool // empty-URL submit raised the dialog alert

	// The pane's presence is the model's because the pane is dismissed by a
	// message; how wide the pane and the list column stand is the shell's own
	// arrangement and is not model state.
	sidebarHidden bool

	prefsOpen   bool
	rowsPerPage int
	unreadOnly  bool

	// The queue holds the oldest toast first. It is model state so a toast is
	// reproducible from a message log and assertable through Update without a
	// frame.
	notes notifications.Queue
}

func initialModel() Model {
	return Model{
		feeds:        hardCodedGroups(),
		selectedFeed: defaultFeedID(),
		currentPage:  1,
		sort:         table.Sort{Column: colPublished, Asc: false},
		openSections: map[int]bool{0: true},
		selectedTab:  0,
		rowsPerPage:  defaultRowsPerPage,
	}
}

// Switching feeds resets the table to page 1 so the user never lands on an
// out-of-range page slice for the new feed.
type SelectFeed struct{ Feed FeedID }

type SelectArticle struct{ Article ArticleID }

// Page is 1-indexed.
type SetPage struct{ Page int }

// The message resets the table to page 1: narrowing the run shrinks the result
// set, so the current page can fall out of range. The search field lands one
// per keystroke, and one with the empty text when its clear mark or Escape
// takes the query back. The query is model state because the page reset it
// forces is a model edit, and a test that drives this app through messages
// could not otherwise see or set the visible article set.
type SetQuery struct{ Text string }

type SetSort struct{ Sort table.Sort }

// A heading emits exactly one ToggleSection per click, so this reducer owns
// the open set and the rail owns nothing but the drawing.
type ToggleSection struct{ Idx int }

// Idx 0 is Reader, 1 Raw and 2 Comments. Out-of-range values are stored as-is;
// patterns/tabs renders them as "no tab selected".
type SelectTab struct{ Idx int }

// The reducer owns the flip so the anchor click callback needs no read-back
// mirror of the current open state.
type ToggleShare struct{}

// Destination clicks and the popover's OnDismiss (outside press, arbitration)
// emit this message.
type CloseShare struct{}

// Which row's confirm is open is window state, so the model holds it and the
// rail reads it, rather than the row holding a flag that the frame taking the
// click has already read past. The field names a single feed, which is the
// same answer the popover arbiter gives.
type ToggleDeleteConfirm struct{ Feed FeedID }

// The popover's OnDismiss (outside press, arbitration) emits this message.
type CloseDeleteConfirm struct{}

// This message is the one answer the shell's Toggle Sidebar button gives,
// wherever that button stands.
type ToggleSidebar struct{}

// The open clears any stale alert flag so a fresh open never starts with the
// empty-URL banner showing.
type OpenAddFeed struct{}

type CloseAddFeed struct{}

// The success toast is fired from the click callback, because the reducer is
// pure.
type SubmitFeed struct{ URL string }

// When the deleted feed was the selected one, the table resets to page 1,
// since the old slice no longer applies.
type ConfirmDelete struct{ Feed FeedID }

type OpenPreferences struct{}

type ClosePreferences struct{}

// The message resets the table to page 1: a bigger page size shrinks the page
// count, so the current page can fall out of range.
type SetRowsPerPage struct{ Rows int }

// The message resets the table to page 1: hiding read articles shrinks the
// result set.
type ToggleUnreadOnly struct{}

func Update(model Model, msg mvu.Message) (Model, mvu.Command) {
	switch m := msg.(type) {
	case notifications.Requested:
		// Read the lifetime off the queued toast rather than re-deriving it,
		// so the timer and the fade the stack paints cannot disagree.
		queue, t := model.notes.Add(m)
		model.notes = queue
		return model, notifications.Expire(t.ID, t.Lifetime)
	case notifications.Expired:
		model.notes = model.notes.Remove(m.ID)
	case SelectFeed:
		model.selectedFeed = m.Feed
		model.currentPage = 1
	case SelectArticle:
		model.selectedArticle = m.Article
	case SetPage:
		model.currentPage = m.Page
	case SetQuery:
		model.query = m.Text
		model.currentPage = 1
	case SetSort:
		model.sort = m.Sort
	case ToggleSection:
		// The map is copied rather than written through, because the model is
		// a value every frame reads and a map shared with the last one would
		// change under it.
		next := make(map[int]bool, len(model.openSections)+1)
		for i, on := range model.openSections {
			if on && i != m.Idx {
				next[i] = true
			}
		}
		if !model.openSections[m.Idx] {
			next[m.Idx] = true
		}
		model.openSections = next
	case SelectTab:
		model.selectedTab = m.Idx
	case ToggleShare:
		model.shareOpen = !model.shareOpen
	case CloseShare:
		model.shareOpen = false
	case ToggleDeleteConfirm:
		if model.confirmDelete == m.Feed {
			model.confirmDelete = ""
			break
		}
		model.confirmDelete = m.Feed
	case CloseDeleteConfirm:
		model.confirmDelete = ""
	case ToggleSidebar:
		model.sidebarHidden = !model.sidebarHidden
	case OpenAddFeed:
		model.addFeedOpen = true
		model.addFeedError = false
	case CloseAddFeed:
		model.addFeedOpen = false
		model.addFeedError = false
	case SubmitFeed:
		if strings.TrimSpace(m.URL) == "" {
			// URL validation beyond non-empty is out of scope.
			model.addFeedError = true
			break
		}
		model.feeds = appendFeed(model.feeds, m.URL)
		model.addFeedOpen = false
		model.addFeedError = false
	case ConfirmDelete:
		model.feeds = deleteFeed(model.feeds, m.Feed)
		model.confirmDelete = ""
		if model.selectedFeed == m.Feed {
			model.selectedFeed = firstFeedID(model.feeds)
			model.currentPage = 1
		}
	case OpenPreferences:
		model.prefsOpen = true
	case ClosePreferences:
		model.prefsOpen = false
	case SetRowsPerPage:
		if m.Rows > 0 {
			model.rowsPerPage = m.Rows
			model.currentPage = 1
		}
	case ToggleUnreadOnly:
		model.unreadOnly = !model.unreadOnly
		model.currentPage = 1
	}
	return model, mvu.DoNothing()
}

// The group set is fixed, so new feeds join an existing group rather than
// spawning a section.
func appendFeed(groups []feedGroup, url string) []feedGroup {
	url = strings.TrimSpace(url)
	out := cloneGroups(groups)
	if len(out) == 0 {
		out = []feedGroup{{Title: "Feeds"}}
	}
	entry := feedEntry{ID: FeedID("added:" + url), Title: url}
	out[0].Entries = append(append([]feedEntry(nil), out[0].Entries...), entry)
	sortRailEntries(out)
	return out
}

// The group stays in place, possibly empty, so the section count stays fixed.
func deleteFeed(groups []feedGroup, id FeedID) []feedGroup {
	out := cloneGroups(groups)
	for gi := range out {
		kept := out[gi].Entries[:0:0]
		for _, e := range out[gi].Entries {
			if e.ID != id {
				kept = append(kept, e)
			}
		}
		out[gi].Entries = kept
	}
	return out
}

// The result is the empty FeedID if every group is empty.
func firstFeedID(groups []feedGroup) FeedID {
	for _, g := range groups {
		if len(g.Entries) > 0 {
			return g.Entries[0].ID
		}
	}
	return ""
}

// The copy is deep so a reducer mutation never aliases the previous Model's
// feed tree.
func cloneGroups(groups []feedGroup) []feedGroup {
	out := make([]feedGroup, len(groups))
	for i, g := range groups {
		g.Entries = append([]feedEntry(nil), g.Entries...)
		out[i] = g
	}
	return out
}
