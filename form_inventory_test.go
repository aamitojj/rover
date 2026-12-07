package main

import "testing"

func TestStaticFormInventory(t *testing.T) {
	b := []byte(`<form name="contact" method="post" data-netlify="true"><input name="email" value="private@example.com"><input type="password" name="pass"><input type="file" name="file"></form><form action="https://example.org/collect?secret=abc" method="POST"><textarea name="message"></textarea></form><form><input name="q"></form>`)
	got := inspectHTMLForms("index.html", b)
	if len(got) != 3 || got[0].Mode != "Netlify backend required" || got[0].Fields != 3 || !got[0].Password || !got[0].Upload {
		t.Fatalf("unexpected forms: %+v", got)
	}
	if got[1].Action != "example.org/collect" || got[1].Mode != "external endpoint not verified" || got[2].Mode != "GET navigation" {
		t.Fatalf("unexpected form classification: %+v", got)
	}
	if analyticsPath("/account?token=abc#fragment") != "/account" || analyticsPath("") != "/" {
		t.Fatal("analytics path retained sensitive URL data")
	}
}

func TestStudioEditValidator(t *testing.T) {
	if !validStudioEdit(`{"content":"new file"}`, nil) || validStudioEdit("malformed", nil) || validStudioEdit(`{"content":"new file"}`, []ToolCall{{Name: "deploy"}}) {
		t.Fatal("invalid provider fallback validation")
	}
}
