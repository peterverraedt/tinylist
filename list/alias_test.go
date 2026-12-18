package list

import (
	"bytes"
	"log"
	"os"
	"strings"
	"testing"
	"time"
)

// memBackend is a minimal in-memory Backend, just enough for the alias tests
type memBackend struct {
	config Config
	def    Definition
	subs   map[string]*Subscription
}

func (m *memBackend) Config() Config                           { return m.config }
func (m *memBackend) Lists() ([]Definition, error)             { return []Definition{m.def}, nil }
func (m *memBackend) CreateList(Definition) error              { return nil }
func (m *memBackend) ModifyList(string, Definition) error      { return nil }
func (m *memBackend) DeleteList(string) error                  { return nil }
func (m *memBackend) ListUnsubscribe(Definition, string) error { return nil }
func (m *memBackend) ListArchive(Definition, *Message) error   { return nil }
func (m *memBackend) LookupList(a string) (*Definition, error) {
	if a == m.def.Address {
		d := m.def
		return &d, nil
	}
	return nil, nil
}
func (m *memBackend) ListSubscribe(_ Definition, user string) error {
	m.subs[user] = &Subscription{Address: user}
	return nil
}
func (m *memBackend) ListSetBounce(Definition, string, uint16, time.Time) error { return nil }
func (m *memBackend) ListSetAlias(_ Definition, user string, alias string) error {
	m.subs[user].Alias = alias
	return nil
}
func (m *memBackend) ListSubscribers(Definition) ([]Subscription, error) {
	result := []Subscription{}
	for _, s := range m.subs {
		result = append(result, *s)
	}
	return result, nil
}
func (m *memBackend) ListIsSubscribed(_ Definition, user string) (*Subscription, error) {
	if s, ok := m.subs[user]; ok {
		c := *s
		return &c, nil
	}
	return nil, nil
}

func TestAliasCommandAndPosting(t *testing.T) {
	backend := &memBackend{
		config: Config{
			CommandAddress: "lists@botanico.be",
			BouncesAddress: "bounces@botanico.be",
			AdminAddresses: []string{"admin@botanico.be"},
			Debug:          true,
		},
		def:  Definition{Address: "bewoners@botanico.be", Name: "Bewoners Botanico"},
		subs: map[string]*Subscription{},
	}
	bot := NewBot(backend)

	// Admin status is derived from the sender, via Config.AdminAddresses
	run := func(from, subject string) (string, error) {
		return bot.executeCommand(from, subject)
	}

	if _, err := run("admin@botanico.be", "subscribe bewoners@botanico.be --address=gilbertsimons@telenet.be"); err != nil {
		t.Fatal(err)
	}

	// Setting an alias for someone who is not subscribed fails
	if _, err := run("admin@botanico.be", "alias bewoners@botanico.be gilbert@botanico.be --address=nobody@telenet.be"); err == nil {
		t.Error("expected an error for a non-subscriber")
	}

	// Only admins can set aliases
	if _, err := run("gilbertsimons@telenet.be", "alias bewoners@botanico.be gilbert@botanico.be"); err == nil {
		t.Error("a normal user must not be able to set an alias")
	}
	if backend.subs["gilbertsimons@telenet.be"].Alias != "" {
		t.Fatal("alias must not have been set by a normal user")
	}

	out, err := run("admin@botanico.be", "alias bewoners@botanico.be Gilbert@Botanico.be --address=gilbertsimons@telenet.be")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "gilbert@botanico.be") {
		t.Errorf("unexpected output: %q", out)
	}
	if got := backend.subs["gilbertsimons@telenet.be"].Alias; got != "gilbert@botanico.be" {
		t.Fatalf("alias not stored (lowercased): %q", got)
	}

	post := func() string {
		var logs bytes.Buffer
		log.SetOutput(&logs)
		defer log.SetOutput(os.Stderr)

		if err := bot.Handle(strings.NewReader(rawMail)); err != nil {
			t.Fatal(err)
		}
		return logs.String()
	}

	// Subscriber with alias: sent as the alias
	if out := post(); !strings.Contains(out, "From: \"gilbertsimons\" <gilbert@botanico.be>") {
		t.Errorf("expected alias as From:\n%s", out)
	}

	// Clearing the alias falls back to the list address
	if _, err := run("admin@botanico.be", "alias bewoners@botanico.be \"\" --address=gilbertsimons@telenet.be"); err != nil {
		t.Fatal(err)
	}
	if out := post(); !strings.Contains(out, "From: \"gilbertsimons via Bewoners Botanico\" <bewoners@botanico.be>") {
		t.Errorf("expected list address as From after clearing alias:\n%s", out)
	}
}
