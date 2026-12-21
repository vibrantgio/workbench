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
	// It seeds the first provider only when the loaded config has none.
	AuthToken   string
	CurrentChat Chat
	ChatList    ChatList

	Providers       []Provider
	DefaultProvider string
	DefaultModel    string

	Settings SettingsState

	ModelMenu bool

	// The zero value hides the undo bar. Its ConfirmDelete timer only hides the
	// bar: the chat stays undoable through Trash for the whole session.
	Pending PendingDelete
	// The most recent delete is last.
	Trash []PendingDelete
	// The count never resets, so a stale ConfirmDelete timer from an undone
	// delete can never hide the bar of a later delete that reused its slot.
	DeleteGen int

	// The zero value means that the rename dialog is closed.
	Rename RenameState

	// While a stream's chat is current, its deltas apply to CurrentChat.History
	// and the entry holds no buffer. When the user switches away, the visible
	// history is stashed into the entry, and deltas accumulate there until the
	// stream finishes and saves to its own chat's file.
	Streams map[int]StreamState
	// Stream ids are never reused.
	NextStream int

	// It is kept across launches in the arrangement the shell writes, not in
	// config.json: the pane's width and whether it stands are one arrangement
	// and are kept in one place.
	SidebarHidden bool
}

func (model Model) Config() Config {
	return Config{
		LastChat:        model.CurrentChat.Name,
		Providers:       model.Providers,
		DefaultProvider: model.DefaultProvider,
		DefaultModel:    model.DefaultModel,
	}
}

// Typing must never reseed the field under the cursor, so a keystroke does
// not bump Epoch. Only the settle timer that carries the latest EditGen
// checks the key, and only the one that carries the latest WriteGen writes
// the config file. In Errors, no entry means no result yet and "" means the
// key checked out.
//
// NameEpoch keys the Name field alone, so that the field can show the last
// name that applied again while the field that took the keyboard keeps its
// editor.
type SettingsState struct {
	Epoch     int
	NameEpoch int
	Selected  int
	EditGen   int
	WriteGen  int
	Errors    map[string]string
	NameHeld  NameHeld
}

type NameHeld int

const (
	NameApplied NameHeld = iota
	// No reason shows for an empty field: an empty field is a step of an edit.
	NameEmpty
	NameTaken
)

const NameTakenText = "Another provider has this name."

// The list does not show a name's outer spaces, and two names that differ
// only in case read as one name in the list and in the model pickers.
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

type KeyStatus int

const (
	KeyMissing  KeyStatus = iota
	KeyChecking           // no /models result yet
	KeyOK                 // the last fetch succeeded
	KeyBad                // the last fetch failed
)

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

// An empty BaseURL is the OpenAI default.
var ProviderTemplates = []Provider{
	{Name: "OpenAI"},
	{Name: "xAI", BaseURL: "https://api.x.ai/v1"},
	{Name: "OpenRouter", BaseURL: "https://openrouter.ai/api/v1"},
	{Name: "Groq", BaseURL: "https://api.groq.com/openai/v1"},
}

func (model Model) SelectedProvider() (Provider, bool) {
	if model.Settings.Selected < 0 || model.Settings.Selected >= len(model.Providers) {
		return Provider{}, false
	}
	return model.Providers[model.Settings.Selected], true
}

func (model Model) ProviderNamed(name string) (Provider, bool) {
	for _, p := range model.Providers {
		if p.Name == name {
			return p, true
		}
	}
	return Provider{}, false
}

// The bool is false when no provider is configured at all.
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

// Chat is kept up to date across renames. Provider and Model mirror the
// chat's override, so that the stream's saves keep it in the history file.
type StreamState struct {
	Chat     string
	Provider string
	Model    string
	Status   string
	History  []Message
}

// An empty Target means that the dialog is closed. Each open bumps Epoch,
// which keys the rebuild of the dialog's uncontrolled text field, so a
// reopen for the same chat reseeds the field too.
type RenameState struct {
	Target string
	Epoch  int
}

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

// The wire logs hold every raw Responses API event, for the post-mortem of a
// bad exchange.
func (model Model) LogDir() string {
	return filepath.Join(model.DataDir, "logs")
}

func (model Model) TrashDir() string {
	return filepath.Join(model.DataDir, "chats", ".trash")
}

func (model Model) TrashFile(name string) string {
	return filepath.Join(model.DataDir, "chats", ".trash", name)
}

// A name still undoable in the trash is taken too, because a restore must
// never collide.
func (model Model) TakenNames() ChatList {
	names := slices.Clone(model.ChatList)
	for _, pending := range model.Trash {
		names = append(names, pending.Name)
	}
	return names
}

func (model Model) StreamFor(name string) (int, bool) {
	for id, s := range model.Streams {
		if s.Chat == name {
			return id, true
		}
	}
	return 0, false
}

// A reducer mutates a copy: models are values, but maps are shared
// references.
func cloneStreams(streams map[int]StreamState) map[int]StreamState {
	next := make(map[int]StreamState, len(streams)+1)
	maps.Copy(next, streams)
	return next
}

func FreshProviderName(providers []Provider) string {
	name := "Provider"
	for i := 2; ProviderNameTaken(providers, -1, name); i++ {
		name = fmt.Sprintf("Provider %d", i)
	}
	return name
}

func FreshChatName(existing ChatList) string {
	name := "new.jsonl"
	for i := 2; slices.Contains(existing, name); i++ {
		name = fmt.Sprintf("new-%d.jsonl", i)
	}
	return name
}
