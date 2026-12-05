package logger

import (
	"strings"
	"testing"
)

func TestSubscribeFiltersAndKeepsFields(t *testing.T) {
	var got []LogEntry
	unsubscribe := Subscribe(
		func(msg string) bool { return strings.HasPrefix(msg, "[test]") },
		func(e LogEntry) { got = append(got, e) },
	)
	defer unsubscribe()

	Log.Info("[other] ignored")
	Log.WithValues("component", "demo").Info("[test] hello", "n", 1)

	if len(got) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(got))
	}
	if got[0].Fields["component"] != "demo" {
		t.Errorf("fields from WithValues must be kept, got %v", got[0].Fields)
	}

	unsubscribe()
	Log.Info("[test] after unsubscribe")
	if len(got) != 1 {
		t.Error("no entries expected after unsubscribe")
	}
}
