package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
)

type Model struct {
	DataDir string
	// AuthToken is the OPENAI_API_KEY environment value; it only seeds the
	// first provider when the loaded config has none (first run, or a
	// config predating provider support).
	AuthToken   string
	CurrentChat Chat
	ChatList    ChatList

	Providers       []Provider
	DefaultProvider string
	DefaultModel    string

	Settings SettingsState

	// ModelMenu is whether the chat header's model picker is open.
	ModelMenu bool

	// Pending is the delete currently advertised by the undo bar; the zero
	// value means the bar is hidden. Its ConfirmDelete timer only HIDES the
	// bar — the chat stays undoable via Trash for the whole session.
	Pending PendingDelete
	// Trash is the session's undo stack, most recent last. Deleted chats'
	// history files live in ChatDir()/.trash until undone; leftovers are
	// restored into the chat list on next startup.
	Trash []PendingDelete
	// DeleteGen counts deletes monotonically and never resets, so a stale
	// ConfirmDelete timer from an undone delete can never hide the bar of a
	// later one that reused its slot.
	DeleteGen int

	// Rename is the chat whose rename dialog is open; the zero value means
	// closed.
	Rename RenameState

	// Streams tracks in-flight completions by stream id. While a stream's
	// chat is current its deltas apply to CurrentChat.History and the entry
	// holds no buffer; when the user switches away the visible history is
	// stashed into the entry and deltas accumulate there until the stream
	// finishes and saves to ITS chat's file.
	Streams map[int]StreamState
	// NextStream issues stream ids; monotonic, never reused.
	NextStream int

	// SidebarHidden is whether the conversation pane has been sent away.
	// There is no third state and no ratio: the pane is a PANE set into the
	// window, and hidden it takes no width at all — the transcript reflows
	// from the window's own leading edge.
	//
	// It is kept across launches in the arrangement the shell writes, not
	// in config.json: the pane's width and whether it stands are one
	// arrangement and are kept in one place.
	SidebarHidden bool
}

// Config snapshots everything config.json persists.
func (model Model) Config() Config {
	return Config{
		LastChat:        model.CurrentChat.Name,
		Providers:       model.Providers,
		DefaultProvider: model.DefaultProvider,
		DefaultModel:    model.DefaultModel,
	}
}

// SettingsState is the settings dialog's view of the providers, which it
// edits in place. Typing must never reseed the field under the cursor, so
// a keystroke does not bump Epoch. Only the settle timer that carries the
// latest EditGen checks the key, and only the one that carries the latest
// WriteGen writes the config file. In Errors, no entry means no result yet
// and "" means the key checked out.
//
// NameEpoch keys the Name field alone, so that the field can show the last
// name that applied again while the field that took the keyboard keeps its
// editor.
type SettingsState struct {
	Open      bool
	Epoch     int
	NameEpoch int
	Selected  int
	EditGen   int
	WriteGen  int
	Errors    map[string]string
	NameHeld  NameHeld
}

// NameHeld is why the Name field holds a text that did not apply.
type NameHeld int

const (
	NameApplied NameHeld = iota
	// NameEmpty shows no reason: an empty field is a step of an edit.
	NameEmpty
	NameTaken
)

const NameTakenText = "Another provider has this name."

// SameProviderName compares names as the provider list shows them: the
// outer spaces do not show, and two names that differ only in case read as
// one name in the list and in the model pickers.
func SameProviderName(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}

func ProviderNameTaken(providers []Provider, self int, name string) bool {
	for i, p := range providers {
		if i != self && SameProviderName(p.Name, name) {
			return true
		}
	}
	return false
}

// KeyStatus is the settings pane's verdict on one provider's API key,
// derived from the Errors map's tri-state entries.
type KeyStatus int

const (
	KeyMissing  KeyStatus = iota // no key entered
	KeyChecking                  // no /models result yet
	KeyOK                        // the last fetch succeeded
	KeyBad                       // the last fetch failed
)

// KeyStatus classifies the provider's API key by the last /models outcome.
// Keys are trimmed on entry, so an all-blank key never reaches the model.
func (s SettingsState) KeyStatus(p Provider) KeyStatus {
	err, checked := s.Errors[p.Name]
	switch {
	case p.APIKey == "":
		return KeyMissing
	case !checked:
		return KeyChecking
	case err != "":
		return KeyBad
	}
	return KeyOK
}

// ProviderTemplates is the settings template bar: OpenAI-v1-compatible
// endpoints whose Name and BaseURL prefill the selected provider. OpenAI
// leads (an empty BaseURL is the OpenAI default).
var ProviderTemplates = []Provider{
	{Name: "OpenAI"},
	{Name: "xAI", BaseURL: "https://api.x.ai/v1"},
	{Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"},
	{Name: "Groq", BaseURL: "https://api.groq.com/openai/v1"},
}

// SelectedProvider returns the provider the settings fields edit.
func (model Model) SelectedProvider() (Provider, bool) {
	if model.Settings.Selected < 0 || model.Settings.Selected >= len(model.Providers) {
		return Provider{}, false
	}
	return model.Providers[model.Settings.Selected], true
}

// ProviderNamed resolves a provider by name in the live catalogue.
func (model Model) ProviderNamed(name string) (Provider, bool) {
	for _, p := range model.Providers {
		if p.Name == name {
			return p, true
		}
	}
	return Provider{}, false
}

// EffectiveModel resolves the provider and model id prompts in the current
// chat use: the chat's override while it still names a live provider, else
// the global default, else the first configured provider with its first
// cached model. The bool is false when no provider is configured at all.
func (model Model) EffectiveModel() (Provider, string, bool) {
	if model.CurrentChat.Provider != "" {
		if p, ok := model.ProviderNamed(model.CurrentChat.Provider); ok {
			return p, model.CurrentChat.Model, true
		}
	}
	if p, ok := model.ProviderNamed(model.DefaultProvider); ok {
		return p, model.DefaultModel, true
	}
	if len(model.Providers) > 0 {
		p := model.Providers[0]
		id := ""
		if len(p.Models) > 0 {
			id = p.Models[0]
		}
		return p, id, true
	}
	return Provider{}, "", false
}

// StreamState is one in-flight exchange: the chat it belongs to (kept up
// to date across renames) and, while that chat is not current, the
// accumulated history it will persist. Provider/Model mirror the chat's
// override so the stream's saves preserve it in the history file. Status
// is the transient server-side tool indicator the view shows under the
// current chat ("Searching the web…").
type StreamState struct {
	Chat     string
	Provider string
	Model    string
	Status   string
	History  []Message
}

// RenameState drives the rename dialog: Target is the chat filename being
// renamed ("" = dialog closed); Epoch is bumped on every open and keys the
// rebuild of the dialog's uncontrolled text field, so reopening — even for
// the same chat — reseeds it.
type RenameState struct {
	Target string
	Epoch  int
}

// PendingDelete remembers everything needed to undo a chat delete: the name,
// where in the list it sat, and whether it was the selected chat.
type PendingDelete struct {
	Name       string
	Index      int
	WasCurrent bool
	Gen        int
}

func (model Model) ConfigFile() string {
	return filepath.Join(model.DataDir, "config.json")
}

func (model Model) ChatDir() string {
	return filepath.Join(model.DataDir, "chats")
}

func (model Model) ChatFile(name string) string {
	return filepath.Join(model.DataDir, "chats", name)
}

// LogDir holds the wire logs: one JSONL file per launch day recording
// every raw Responses API event, for post-mortems of a bad exchange.
func (model Model) LogDir() string {
	return filepath.Join(model.DataDir, "logs")
}

// TrashDir holds deleted chats' history files while they are undoable.
func (model Model) TrashDir() string {
	return filepath.Join(model.DataDir, "chats", ".trash")
}

func (model Model) TrashFile(name string) string {
	return filepath.Join(model.DataDir, "chats", ".trash", name)
}

// TakenNames returns every chat name that must not be reused: listed chats
// plus everything still undoable in the trash (restoring must never
// collide).
func (model Model) TakenNames() ChatList {
	names := slices.Clone(model.ChatList)
	for _, pending := range model.Trash {
		names = append(names, pending.Name)
	}
	return names
}

// StreamFor returns the id of the in-flight completion for the named chat.
func (model Model) StreamFor(name string) (int, bool) {
	for id, s := range model.Streams {
		if s.Chat == name {
			return id, true
		}
	}
	return 0, false
}

// cloneStreams returns a copy of streams for reducer-safe mutation (models
// are values, but maps are shared references).
func cloneStreams(streams map[int]StreamState) map[int]StreamState {
	next := make(map[int]StreamState, len(streams)+1)
	maps.Copy(next, streams)
	return next
}

// FreshProviderName returns the first of Provider, Provider 2, Provider 3,
// … that no provider has.
func FreshProviderName(providers []Provider) string {
	name := "Provider"
	for i := 2; ProviderNameTaken(providers, -1, name); i++ {
		name = fmt.Sprintf("Provider %d", i)
	}
	return name
}

// FreshChatName returns the first of new.jsonl, new-2.jsonl, new-3.jsonl,
// … not taken by existing.
func FreshChatName(existing ChatList) string {
	name := "new.jsonl"
	for i := 2; slices.Contains(existing, name); i++ {
		name = fmt.Sprintf("new-%d.jsonl", i)
	}
	return name
}
