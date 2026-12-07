package main

import (
	"bytes"
	"fmt"
	"io"
	"testing"
)

func BenchmarkWorkspaceSnapshot(b *testing.B) {
	data := bytes.Repeat([]byte("Rover sample website content. "), 100)
	entries := make([]srcEntry, 201)
	for i := range entries {
		name := fmt.Sprintf("assets/file-%03d.txt", i)
		if i == 0 {
			name = "index.html"
		}
		entries[i] = srcEntry{Path: name, Size: int64(len(data)), Open: func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(data)), nil
		}}
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(data) * len(entries)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ws, err := newWorkspace(append([]srcEntry(nil), entries...), "benchmark")
		if err != nil {
			b.Fatal(err)
		}
		ws.Close()
	}
}
