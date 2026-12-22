package persist

import (
	"path/filepath"
	"testing"

	"github.com/bc1qwerty/txid-bot-framework/pkg/store"
)

func TestStreaks_CountsFailuresInARow(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "posts.db"), "test")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer st.Close()
	s, err := OpenStreaks(st.DB())
	if err != nil {
		t.Fatalf("OpenStreaks: %v", err)
	}
	if got := s.Note("82cook", true); got != 1 {
		t.Errorf("first failure = %d, want 1", got)
	}
	if got := s.Note("82cook", true); got != 2 {
		t.Errorf("second failure = %d, want 2", got)
	}
	if got := s.Note("클리앙", true); got != 1 {
		t.Errorf("another community = %d, want 1", got)
	}
	if got := s.Note("82cook", false); got != 0 {
		t.Errorf("success = %d, want 0", got)
	}
	if got := s.Note("82cook", true); got != 1 {
		t.Errorf("failure after a success = %d, want 1", got)
	}
}
