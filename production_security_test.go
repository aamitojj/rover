package main

import (
	"strings"
	"testing"
)

func TestUnsafeUploadPaths(t *testing.T) {
	for _, p := range []string{"a/aux.txt", "a/file.txt:stream", "a/trailing. ", "a/COM1.txt", "a/line\nfeed", "a/../x"} {
		if _, err := cleanRel(p); err == nil {
			t.Errorf("accepted unsafe path %q", p)
		}
	}
}

func TestIncompleteWorkspaceCannotPublish(t *testing.T) {
	dir := writeTree(t, map[string]string{"index.html": "<h1>test</h1>"})
	entries, err := dirEntries(dir)
	if err != nil {
		t.Fatal(err)
	}
	entries = append(entries, entries[0])
	ws, err := newWorkspace(entries, "duplicate")
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	if !ws.unpackFailed {
		t.Fatal("duplicate upload was not marked incomplete")
	}
	if err := deployWorkspace(&Job{}, "unused", ws); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("incomplete deployment not blocked: %v", err)
	}
}

func TestTargetSpecificConnectionGate(t *testing.T) {
	c := &Config{Servers: []*ServerProfile{{ID: "local", Kind: "thispc"}, {ID: "direct", Engine: "lite"}, {ID: "legacy", Engine: "coolify"}}}
	for _, id := range []string{"local", "direct"} {
		if deploymentNeedsActiveSSH(c, &Site{Server: id}, false) {
			t.Fatalf("%s requires unrelated active SSH", id)
		}
	}
	if !deploymentNeedsActiveSSH(c, &Site{Server: "legacy"}, false) || deploymentNeedsActiveSSH(c, &Site{Server: "legacy"}, true) {
		t.Fatal("legacy or draft gate wrong")
	}
}
