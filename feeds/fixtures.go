package main

import (
	"fmt"
	"time"
)

type FeedID string

type ArticleID string

type feedEntry struct {
	ID    FeedID
	Title string
	// A feed with no unread articles draws no count at the trailing end of its
	// row.
	Unread int
}

type feedGroup struct {
	Title   string
	Entries []feedEntry
}

type article struct {
	ID        ArticleID
	FeedID    FeedID
	Title     string
	Author    string
	Published time.Time
	Unread    bool
}

// Each unread count is counted off the article fixture, so the number on a row
// is the number of unread articles the table shows when that row is opened.
func hardCodedGroups() []feedGroup {
	unread := unreadByFeed()
	groups := []feedGroup{
		{
			Title: "Tech",
			Entries: []feedEntry{
				{ID: "go-blog", Title: "Go Blog"},
				{ID: "hn", Title: "Hacker News"},
				{ID: "lobsters", Title: "Lobste.rs"},
			},
		},
		{
			Title: "News",
			Entries: []feedEntry{
				{ID: "bbc", Title: "BBC World"},
				{ID: "reuters", Title: "Reuters"},
			},
		},
		{
			Title: "Personal",
			Entries: []feedEntry{
				{ID: "my-journal", Title: "My Journal"},
			},
		},
	}
	for gi := range groups {
		for ei := range groups[gi].Entries {
			groups[gi].Entries[ei].Unread = unread[groups[gi].Entries[ei].ID]
		}
	}
	sortRailEntries(groups)
	return groups
}

func unreadByFeed() map[FeedID]int {
	out := map[FeedID]int{}
	for _, a := range hardCodedArticles() {
		if a.Unread {
			out[a.FeedID]++
		}
	}
	return out
}

// It seeds the selection so the articles table renders something on launch
// instead of an empty Main slot.
func defaultFeedID() FeedID {
	groups := hardCodedGroups()
	return groups[0].Entries[0].ID
}

// Published timestamps are spaced one day apart so sort-by-Published has a
// strictly-ordered key. The Unread flags are set by hand so the fixture looks
// like an actual reading history rather than a rule.
func hardCodedArticles() []article {
	type spec struct {
		feed   FeedID
		author string
		titles []string
		unread []bool
	}
	specs := []spec{
		{"go-blog", "The Go Team", []string{
			"Go 1.26 Release Notes",
			"Generics: A Year of Lessons",
			"Tracing Goroutine Leaks in Production",
			"Faster Map Iteration in Go 1.26",
			"Profile-Guided Optimisation Revisited",
			"Range-Over-Func: When to Reach For It",
			"Improving the Compiler Diagnostics",
			"Go Modules and the Workspace Pattern",
			"Pprof, Five Years On",
			"Why We Rewrote the GC Pacer",
			"Generics and the Standard Library",
			"Lessons from the Slog Migration",
			"Async-Friendly Patterns in Go",
			"Beyond Channels: Coordination Primitives",
		}, []bool{
			true, true, false, true, false,
			false, false, false, false, false,
			false, false, true, false,
		}},
		{"hn", "submitted", []string{
			"Show HN: A Better Plain-Text Calendar",
			"Postgres 17 Replication: Field Notes",
			"Why I Stopped Using Kubernetes at Home",
			"The Hidden Cost of TypeScript Inference",
			"Rust to Go: A Migration Postmortem",
			"Ask HN: How Do You Handle On-Call Burnout?",
			"WebAssembly Components Are Finally Useful",
			"How Browsers Schedule Animation Frames",
			"The Forgotten History of Smalltalk",
			"Why Latency Beats Throughput in 2026",
			"Show HN: Tiny LLM for Embedded Devices",
			"Static Site Generators Have Gotten Too Complex",
			"On the Death of the Personal Homepage",
			"How We Cut Build Times by 80%",
		}, []bool{
			true, true, true, false, false,
			false, false, false, false, false,
			false, false, false, true,
		}},
		{"lobsters", "various", []string{
			"Type Systems Are Underrated",
			"A Defence of Boring Technology",
			"Notes on the SQLite WAL",
			"Why Vim's Modal Editing Still Wins",
			"Compiler Implementation in Five Weekends",
			"Plan 9 Has More to Teach Us",
			"How I Read Source Code",
			"The Case for Dynamic Languages",
			"Property-Based Testing in Anger",
			"Linux Kernel Locking, Demystified",
			"Reproducible Builds: Lessons Learned",
			"Tail-Call Optimisation Across Compilers",
			"Static Analysis Wins Worth Adopting",
			"Type Inference Without Tears",
		}, []bool{
			true, false, true, false, false,
			false, false, false, false, false,
			false, false, false, false,
		}},
		{"bbc", "BBC Newsroom", []string{
			"Markets React to Central Bank Pause",
			"Climate Summit Reaches Provisional Deal",
			"Election Results: Surprises in the Polls",
			"Tech Regulation Bill Clears Committee",
			"Storms Disrupt Travel Across Europe",
			"Pacific Trade Pact Set to Expand",
			"Universities Face Funding Crunch",
			"AI Safety Conference Concludes",
			"Cancer Trial Shows Promising Results",
			"Energy Grid Stress-Tested in Heat Wave",
			"City Sells Off Historic Waterfront Site",
			"Sports Federation Issues Doping Rules",
			"Migration Policy Faces Court Challenge",
			"New Subsea Cable Goes Live",
		}, []bool{
			true, true, false, true, false,
			false, false, false, false, false,
			false, false, false, false,
		}},
		{"reuters", "Reuters Staff", []string{
			"Currency Markets Steady After Volatility",
			"Earnings Beat Sends Index to Record",
			"Central Bank Signals Slower Hikes",
			"Oil Prices Slip on Demand Concerns",
			"Manufacturing Output Edges Higher",
			"Retail Sales Surprise Analysts",
			"Bond Yields Climb on Inflation Print",
			"Tech Mega-Cap Splits Stock",
			"Trade Talks Resume After Pause",
			"Supply Chain Index Falls Sharply",
			"Housing Starts Rebound from Trough",
			"Service Sector PMI Lifts Outlook",
			"Crypto Custody Rules Draft Released",
			"Insurance Claims Surge After Floods",
		}, []bool{
			true, false, false, false, false,
			false, false, false, false, false,
			false, false, false, true,
		}},
		{"my-journal", "me", []string{
			"Notebook: Morning Walk Through the Park",
			"On Slowing Down at the Right Moments",
			"Reading List for the Quarter",
			"Coffee, Calm, and Continuous Learning",
			"The Garden Almost Survived the Frost",
			"A Letter I Did Not Send",
			"Late-Night Thoughts on Pacing",
			"Three Habits Worth Keeping",
			"A Year of Saying No More Often",
			"Notes on a Book I Did Not Finish",
			"Why I Keep Coming Back to Pencil",
			"Travel Plans for the Long Weekend",
			"On the Pleasure of Re-Reading",
			"A Short Inventory of Joys",
		}, []bool{
			true, true, true, false, false,
			false, false, false, false, false,
			false, false, false, false,
		}},
	}
	base := time.Date(2026, 5, 13, 12, 0, 0, 0, time.UTC)
	var out []article
	k := 0
	for _, s := range specs {
		for i, t := range s.titles {
			out = append(out, article{
				ID:        ArticleID(fmt.Sprintf("%s-%02d", s.feed, i+1)),
				FeedID:    s.feed,
				Title:     t,
				Author:    s.author,
				Published: base.AddDate(0, 0, -k),
				Unread:    s.unread[i],
			})
			k++
		}
	}
	return out
}

// A linear scan is cheap and runs only on detail-pane emissions, not per
// frame.
func articleByID(id ArticleID) (article, bool) {
	for _, a := range hardCodedArticles() {
		if a.ID == id {
			return a, true
		}
	}
	return article{}, false
}

// The paragraphs interpolate the article's title and author so switching
// articles visibly changes the pane.
func hardCodedBody(a article) string {
	return "" +
		a.Title + " — by " + a.Author + ".\n\n" +
		"The argument here is simple enough to state in a sentence and " +
		"awkward enough in practice to fill a dozen paragraphs: most of " +
		"the pain shows up only once the happy path meets production " +
		"traffic, existing data, and the two or three callers nobody " +
		"remembers writing. " + a.Author + " walks through what changed, " +
		"why the old approach quietly worked for years, and where it " +
		"started to creak.\n\n" +
		"A second paragraph rounds it out with the caveats: this trades a " +
		"little upfront complexity for fewer surprises later, it assumes " +
		"you already have decent test coverage, and it is not a drop-in " +
		"fix for every team's constraints. Read the comments below " +
		"before you copy anything into production.\n\n" +
		"Published " + a.Published.Format("January 2, 2006") + " in feed “" +
		string(a.FeedID) + "”."
}

type comment struct {
	Author string
	Text   string
}

func hardCodedComments() []comment {
	return []comment{
		{Author: "ada", Text: "Great write-up — the second paragraph nails it."},
		{Author: "lin", Text: "Counterpoint: this overstates the trade-offs."},
		{Author: "sam", Text: "Bookmarking this for the weekend read."},
		{Author: "kit", Text: "The fixture comments are remarkably on-topic."},
	}
}
