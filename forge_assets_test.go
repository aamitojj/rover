package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/xml"
	"image/png"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestForgeBrandAssets(t *testing.T) {
	for _, name := range []string{"web/logo.svg", "web/jiv-emblem.svg"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		d := xml.NewDecoder(bytes.NewReader(b))
		for {
			if _, err := d.Token(); err != nil {
				if err != io.EOF {
					t.Fatalf("%s: %v", name, err)
				}
				break
			}
		}
	}
	for _, name := range []string{"web/icon.png.b64", "winres/icon.png.b64"} {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := base64.StdEncoding.DecodeString(string(b))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
			t.Fatalf("incorrect icon dimensions: %v", img.Bounds())
		}
	}
	b, err := os.ReadFile("winres/icon.ico.b64")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := base64.StdEncoding.DecodeString(string(b))
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 6 || binary.LittleEndian.Uint16(raw[0:2]) != 0 || binary.LittleEndian.Uint16(raw[2:4]) != 1 {
		t.Fatal("invalid Windows ICO header")
	}
	n := int(binary.LittleEndian.Uint16(raw[4:6]))
	if n != 7 || len(raw) < 6+n*16 {
		t.Fatal("invalid Windows ICO image directory")
	}
	for i := 0; i < n; i++ {
		entry := raw[6+i*16 : 6+(i+1)*16]
		size := int(binary.LittleEndian.Uint32(entry[8:12]))
		offset := int(binary.LittleEndian.Uint32(entry[12:16]))
		if size < 40 || offset < 6+n*16 || offset+size > len(raw) {
			t.Fatal("invalid Windows ICO entry")
		}
		if entry[0] == 0 || entry[0] == 128 {
			if _, err := png.Decode(bytes.NewReader(raw[offset : offset+size])); err != nil {
				t.Fatal(err)
			}
		} else if binary.LittleEndian.Uint32(raw[offset:offset+4]) != 40 {
			t.Fatal("invalid Windows bitmap icon header")
		}
	}
}

func TestForgeIconIDs(t *testing.T) {
	b, err := os.ReadFile("web/icons.js")
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`<symbol id=\\"i-([a-z0-9-]+)\\"`)
	ids := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(string(b), -1) {
		if ids[m[1]] {
			t.Fatalf("duplicate icon %s", m[1])
		}
		ids[m[1]] = true
	}
	if len(ids) != 158 {
		t.Fatalf("expected 158 generic icons, got %d", len(ids))
	}
	for _, n := range []string{"layout-dashboard", "server", "cpu", "bot", "network", "list-todo", "chart-line", "settings", "search"} {
		if !ids[n] {
			t.Fatalf("missing icon %s", n)
		}
	}
	index, err := os.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	for _, asset := range []string{"/static/forge.css", "/static/forge.js", "/static/logo.svg"} {
		if !strings.Contains(string(index), asset) {
			t.Fatalf("missing interface asset: %s", asset)
		}
	}
}
