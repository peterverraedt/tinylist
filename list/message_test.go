package list

import (
	"strings"
	"testing"
)

func testMessage(t *testing.T, raw string) *Message {
	t.Helper()
	msg := &Message{}
	if err := msg.FromReader(strings.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	return msg
}

const rawMail = "From: <gilbertsimons@telenet.be>\r\n" +
	"To: <bewoners@botanico.be>\r\n" +
	"Date: Thu, 17 Dec 2026 11:30:26 +0100\r\n" +
	"Message-Id: <1@telenet.be>\r\n" +
	"DKIM-Signature: v=1; d=telenet.be; s=r26; b=abc\r\n" +
	"Subject: buitenschrijnwerk\r\n" +
	"\r\nBeste,\r\n"

func testList() *list {
	return &list{Definition: Definition{Address: "bewoners@botanico.be", Name: "Bewoners Botanico"}}
}

func TestResendAsRewritesFrom(t *testing.T) {
	out := testMessage(t, rawMail).ResendAs(testList(), "lists@botanico.be", true, "").String()

	for _, want := range []string{
		"From: \"gilbertsimons via Bewoners Botanico\" <bewoners@botanico.be>\r\n",
		"Reply-To: <gilbertsimons@telenet.be>\r\n",
		"X-Original-From: <gilbertsimons@telenet.be>\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(strings.ToLower(out), "dkim-signature") {
		t.Errorf("author DKIM signature should be dropped:\n%s", out)
	}
}

func TestResendAsDisplayNameAndExistingReplyTo(t *testing.T) {
	raw := strings.Replace(rawMail, "From: <gilbertsimons@telenet.be>", "From: \"Gilbert Simons\" <gilbertsimons@telenet.be>", 1)
	raw = strings.Replace(raw, "Subject:", "Reply-To: <other@example.com>\r\nSubject:", 1)
	out := testMessage(t, raw).ResendAs(testList(), "lists@botanico.be", true, "").String()

	if !strings.Contains(out, "From: \"Gilbert Simons via Bewoners Botanico\" <bewoners@botanico.be>\r\n") {
		t.Errorf("unexpected From:\n%s", out)
	}
	if !strings.Contains(out, "Reply-To: <other@example.com>\r\n") || strings.Contains(out, "Reply-To: <gilbertsimons") {
		t.Errorf("existing Reply-To must be kept:\n%s", out)
	}
}

func TestResendAsNonASCIIAndEmailInName(t *testing.T) {
	raw := strings.Replace(rawMail, "From: <gilbertsimons@telenet.be>", "From: \"Zoë Peeters\" <zoe@example.com>", 1)
	out := testMessage(t, raw).ResendAs(testList(), "lists@botanico.be", true, "").String()
	if !strings.Contains(out, "<bewoners@botanico.be>") || !strings.Contains(out, "=?utf-8?") {
		t.Errorf("non-ASCII name should be RFC 2047 encoded:\n%s", out)
	}

	raw = strings.Replace(rawMail, "From: <gilbertsimons@telenet.be>", "From: \"boss@bank.com\" <evil@example.com>", 1)
	out = testMessage(t, raw).ResendAs(testList(), "lists@botanico.be", true, "").String()
	if !strings.HasPrefix(out, "From: \"boss via Bewoners Botanico\" <bewoners@botanico.be>\r\n") {
		t.Errorf("email address in display name must be stripped:\n%s", out)
	}
}

func TestResendAsKeepsFromWhenDisabled(t *testing.T) {
	out := testMessage(t, rawMail).ResendAs(testList(), "lists@botanico.be", false, "").String()

	if !strings.Contains(out, "From: <gilbertsimons@telenet.be>\r\n") {
		t.Errorf("From must be untouched:\n%s", out)
	}
	if !strings.Contains(strings.ToLower(out), "dkim-signature") {
		t.Errorf("DKIM signature must be kept:\n%s", out)
	}
	if strings.Contains(out, "Reply-To") || strings.Contains(out, "X-Original-From") {
		t.Errorf("no extra headers expected:\n%s", out)
	}
}

func TestConfigRewriteFrom(t *testing.T) {
	for value, want := range map[string]bool{"": true, "always": true, "ALWAYS": true, "never": false, " Never ": false} {
		if got := (Config{RewriteFrom: value}).rewriteFrom(); got != want {
			t.Errorf("rewrite_from=%q: got %v, want %v", value, got, want)
		}
	}
}

func TestResendAsUsesSenderAlias(t *testing.T) {
	raw := strings.Replace(rawMail, "From: <gilbertsimons@telenet.be>", "From: \"Gilbert Simons\" <gilbertsimons@telenet.be>", 1)
	out := testMessage(t, raw).ResendAs(testList(), "lists@botanico.be", true, "gilbert@botanico.be").String()

	for _, want := range []string{
		"From: \"Gilbert Simons\" <gilbert@botanico.be>\r\n",
		"Sender: Bewoners Botanico <bewoners@botanico.be>\r\n",
		"Reply-To: \"Gilbert Simons\" <gilbertsimons@telenet.be>\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "via") {
		t.Errorf("an alias must not be combined with \"via\":\n%s", out)
	}

	// Without rewriting, the alias is not used
	out = testMessage(t, raw).ResendAs(testList(), "lists@botanico.be", false, "gilbert@botanico.be").String()
	if strings.Contains(out, "gilbert@botanico.be") {
		t.Errorf("alias must not be used when rewrite_from is never:\n%s", out)
	}
}

func TestResendAsListIDAndUnnamedList(t *testing.T) {
	// A list created without --name must not produce "via " or an e-mail address in a display name
	unnamed := &list{Definition: Definition{Address: "fallbacktest@botanico.be"}}
	out := testMessage(t, rawMail).ResendAs(unnamed, "lists@botanico.be", true, "").String()

	for _, want := range []string{
		"From: \"gilbertsimons via fallbacktest\" <fallbacktest@botanico.be>\r\n",
		"Sender: fallbacktest <fallbacktest@botanico.be>\r\n",
		// RFC 2919: the List-Id identifier is a domain-like label, not an e-mail address
		"List-Id: fallbacktest <fallbacktest.botanico.be>\r\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}

	out = testMessage(t, rawMail).ResendAs(testList(), "lists@botanico.be", true, "").String()
	if !strings.Contains(out, "List-Id: Bewoners Botanico <bewoners.botanico.be>\r\n") {
		t.Errorf("unexpected List-Id:\n%s", out)
	}
}
