package main

import (
	"errors"
	"io"
	"testing"
)

func TestUploadRetryClassification(t *testing.T) {
	if !transientUploadError(io.ErrUnexpectedEOF) || transientUploadError(errors.New("permission denied")) {
		t.Fatal("unexpected retry classification")
	}
	calls := 0
	err := retryArchiveUpload(func(int) error {
		calls++
		if calls == 1 {
			return io.EOF
		}
		return nil
	})
	if err != nil || calls != 2 {
		t.Fatalf("retry: calls=%d err=%v", calls, err)
	}
	calls = 0
	err = retryArchiveUpload(func(int) error {
		calls++
		return errors.New("permission denied")
	})
	if err == nil || calls != 1 {
		t.Fatalf("permanent error: calls=%d err=%v", calls, err)
	}
}
