package storage

import (
	"bytes"
	"context"
	"io"
	"os"
	"strings"
	"testing"
)

func TestLocalProviderContract(t *testing.T) {
	root := t.TempDir()
	provider, err := NewLocal(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	content := []byte("keel storage contract")
	if err := provider.Put(ctx, "1/2026/11/example.txt", bytes.NewReader(content), int64(len(content)), "text/plain"); err != nil {
		t.Fatal(err)
	}
	reader, err := provider.Open(ctx, "1/2026/11/example.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(reader)
	reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("content mismatch: %q", got)
	}
	if err := provider.Delete(ctx, "1/2026/11/example.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root + "/1/2026/11/example.txt"); !os.IsNotExist(err) {
		t.Fatalf("object should be deleted, stat err=%v", err)
	}
}

func TestLocalProviderRejectsTraversal(t *testing.T) {
	provider, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../escape", "../../etc/passwd", "/../../escape"} {
		if _, err := provider.Open(context.Background(), key); err == nil {
			t.Fatalf("expected traversal key %q to be rejected", key)
		}
	}
}

func TestLocalProviderDetectsSizeMismatch(t *testing.T) {
	provider, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	err = provider.Put(context.Background(), "object", strings.NewReader("abc"), 99, "text/plain")
	if err == nil {
		t.Fatal("expected size mismatch")
	}
}
