package main

import "time"

type LoadState struct{}

// The API also defines a system role; nothing here sends or receives one, so
// no constant stands for it.
const (
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// A note carries no role, because the application, not the API, wrote it.
type MessageKind string

const (
	// A settled turn is the only kind sent to the model.
	KindTurn MessageKind = "turn"
	// It never reaches the model or the history file; only a settled turn does.
	KindArriving MessageKind = "arriving"
	// It is persisted so a failed exchange is never a silent one.
	KindFailed MessageKind = "failed"
	// A note never reaches the model or the history file.
	KindNote MessageKind = "note"
)

type Citation struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

// The lowercase JSON tags match the wire shape of the pre-JSONL history
// files, so legacy arrays decode into it directly, with no kind: adoptKind
// supplies it.
type Message struct {
	Role      string      `json:"role,omitempty"`
	Kind      MessageKind `json:"kind,omitempty"`
	Content   string      `json:"content"`
	Citations []Citation  `json:"citations,omitempty"`
}

// An answer still arriving is one: the kind says how far along it is, not
// whose it is. A failed turn carries the assistant's role too and is not one,
// so the kind is part of the test.
func (m Message) IsAssistantTurn() bool {
	return m.Role == RoleAssistant && (m.Kind == KindTurn || m.Kind == KindArriving)
}

// A row that is not arriving is returned unchanged, which is what makes it
// safe on the tail of a history whose last row may be anything.
func (m Message) Settled() Message {
	if m.Kind == KindArriving {
		m.Kind = KindTurn
	}
	return m
}

// Before role and kind were separate, the role field carried both, so
// "error", "pending" and "status" rows arrive with no kind and a role that
// names no sender.
func adoptKind(m Message) Message {
	if m.Kind != "" {
		return m
	}
	switch m.Role {
	case "error":
		m.Role, m.Kind = RoleAssistant, KindFailed
	case "pending":
		m.Role, m.Kind = RoleAssistant, KindArriving
	case "status":
		m.Role, m.Kind = "", KindNote
	default:
		m.Kind = KindTurn
	}
	return m
}

func adoptKinds(history []Message) []Message {
	for i := range history {
		history[i] = adoptKind(history[i])
	}
	return history
}

// An empty BaseURL means the OpenAI default. Models caches the ids of the
// last successful /models fetch so pickers have entries while offline.
// WebSearch is supported by xAI and OpenAI; leave it off for providers that
// reject unknown tools.
type Provider struct {
	Name      string
	BaseURL   string
	APIKey    string
	WebSearch bool
	Models    []string
}

type Config struct {
	LastChat string
	// DefaultProvider and DefaultModel name the model new prompts use unless the
	// chat carries its own override.
	Providers       []Provider
	DefaultProvider string
	DefaultModel    string
}

// Both halves of the switch send it: a control that travels with the pane
// cannot be the one that recalls it.
type ToggleSidebar struct{}

type Prompt struct {
	Content string
}

type ChatList []string

type SelectChat struct {
	Name string
}

type DeleteChat struct {
	Name string
}

type UndoDelete struct{}

// It only takes effect while Gen matches the pending delete's generation.
type ConfirmDelete struct {
	Gen int
}

type NewChat struct{}

type OpenRename struct {
	Name string
}

type CloseRename struct{}

// The extension is optional. An invalid name leaves the dialog open.
type RenameChat struct {
	To string
}

type AddProvider struct{}

type RemoveProvider struct{}

type SelectProvider struct {
	Index int
}

type ProviderField int

const (
	FieldName ProviderField = iota
	FieldBaseURL
	FieldAPIKey
)

// The fields keep their own text, so the update receives each change and the
// model holds the provider as typed.
type EditProvider struct {
	Field ProviderField
	Text  string
}

type EndNameEdit struct{}

type ToggleWebSearch struct{}

// The API key stays as typed.
type ApplyTemplate struct {
	Index int
}

type SetDefaultModel struct {
	Provider string
	Model    string
}

type RefreshModels struct{}

// Only the one that carries the latest EditGen checks the key, so a check
// runs once the typing stops.
type ProviderEditSettled struct {
	Gen      int
	Provider string
}

// Only the one that carries the latest WriteGen writes the config file, so
// the file is written once the typing stops.
type SettingsWriteSettled struct {
	Gen int
}

type ModelsFetched struct {
	Provider string
	Models   []string
	Err      string
}

type OpenModelMenu struct{}
type CloseModelMenu struct{}

// Empty Provider and Model revert the chat to the global default.
type SetChatModel struct {
	Provider string
	Model    string
}

// Provider and Model, when set, override the global default for prompts sent
// from this chat; they persist in the chat's history file. Loaded guards
// writes against clobbering a chat whose disk load is still in flight.
type Chat struct {
	Name     string
	Provider string
	Model    string
	Loaded   bool
	History  []Message
}

// The types "user", "assistant" and "error" are the shape written before
// role and kind were separate, and are still replayed. Unknown types are
// skipped on replay, so the format can grow without breaking older builds.
type ChatEvent struct {
	Time      time.Time   `json:"time"`
	Type      string      `json:"type"`
	Provider  string      `json:"provider,omitempty"`
	Model     string      `json:"model,omitempty"`
	Role      string      `json:"role,omitempty"`
	Kind      MessageKind `json:"kind,omitempty"`
	Text      string      `json:"text,omitempty"`
	Citations []Citation  `json:"citations,omitempty"`
	// Only the pre-separation shape uses Error; a "message" event puts the error
	// in Text.
	Error string `json:"error,omitempty"`
}

func MessageEvent(m Message) ChatEvent {
	return ChatEvent{Type: "message", Role: m.Role, Kind: m.Kind, Text: m.Content, Citations: m.Citations}
}

type ChatFile struct {
	Provider string
	Model    string
	History  []Message
}

// Stream messages tag Responses API events with the stream that produced
// them, so the reducer can route them to the chat that asked, even after the
// user switches away, renames the chat, or deletes it.

type AssistantDelta struct {
	Stream int
	Text   string
}

// An empty Status clears the indicator. It is never persisted.
type ToolStatus struct {
	Stream int
	Status string
}

type CitationAdded struct {
	Stream int
	URL    string
	Title  string
}

type StreamCompleted struct {
	Stream int
}

type StreamFailed struct {
	Stream int
	Err    string
}

// It arrives when the transport closes for any reason. After a
// StreamCompleted or a StreamFailed it is a no-op; a stream still tracked
// here ended silently and is treated as failed.
type StreamDone struct {
	Stream int
}

// The tag makes sure that a slow load never overwrites a different (or
// streaming) conversation.
type HistLoaded struct {
	Chat     string
	Provider string
	Model    string
	History  []Message
}
