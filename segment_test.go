package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestEveryTruncatedRecordBoundary(t *testing.T) {
	for length := 1; length < width; length++ {
		path := filepath.Join(t.TempDir(), "sample.seg")
		first, second := encode(record{1, 5, 1, 20}), encode(record{2, 6, 1, 21})
		payload := append(append([]byte(magic), first[:]...), second[:length]...)
		if err := os.WriteFile(path, payload, 0600); err != nil {
			t.Fatal(err)
		}
		repaired, err := recoverFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if repaired.tail != length || len(repaired.records) != 1 {
			t.Fatal(length, repaired)
		}
		if err = repaired.append(2, 1, -3); err != nil {
			t.Fatal(err)
		}
		if err = repaired.file.Close(); err != nil {
			t.Fatal(err)
		}
		again, err := recoverFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rows := again.query(1, 0, 6)
		again.file.Close()
		if len(rows) != 2 || rows[0].sequence != 2 || rows[0].reading != -3 || again.tail != 0 {
			t.Fatal(rows)
		}
	}
}

func TestCompleteBadRecordPreservesBytes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.seg")
	first := encode(record{1, 5, 1, 20})
	first[5] ^= 1
	payload := append([]byte(magic), first[:]...)
	if err := os.WriteFile(path, payload, 0600); err != nil {
		t.Fatal(err)
	}
	if segment, err := recoverFile(path); err == nil {
		segment.file.Close()
		t.Fatal("complete corrupt record was accepted")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, payload) {
		t.Fatal("corrupt file was changed", err)
	}
}
