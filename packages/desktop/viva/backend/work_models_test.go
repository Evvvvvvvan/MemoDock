package backend

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWorkModelIntegrity(t *testing.T) {
	payload := []byte("fixture")
	m := workModel{Name: "fixture", File: "test.gguf", Size: int64(len(payload)), Digest: vaultDigest(payload)}
	for _, bad := range []string{"fixtur", "fixture2", "invalid"} {
		if e := checkWeights(strings.NewReader(bad), io.Discard, m); !errors.Is(e, errWeights) {
			t.Fatal("长度或摘要没有生效", e)
		}
	}
	s := newService(t.Context(), newStoreFixture(t), "")
	path := filepath.Join(s.Dir, "models", m.File)
	if e := os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(path, payload, 0600); e != nil {
		t.Fatal(e)
	}
	if value, e := s.modelFile(context.Background(), m, &modelRun{}); e != nil || value != path {
		t.Fatal(value, e)
	}
	if e := os.WriteFile(path, []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e := s.modelFile(t.Context(), m, &modelRun{}); !errors.Is(e, errWeights) {
		t.Fatal(e)
	}
	if e := s.modelAction("other", true); e == nil {
		t.Fatal("未批准的模型")
	}
}
