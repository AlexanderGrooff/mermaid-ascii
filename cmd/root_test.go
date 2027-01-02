package cmd

import (
	"os"
	"strings"
	"testing"
)

func TestResolveMaxWidth(t *testing.T) {
	var stdout *os.File
	if width, err := resolveMaxWidth("", stdout); err != nil || width != 0 {
		t.Fatalf("empty width = %d, %v", width, err)
	}
	if width, err := resolveMaxWidth("37", stdout); err != nil || width != 37 {
		t.Fatalf("numeric width = %d, %v", width, err)
	}
	for _, value := range []string{"0", "-1", "wide"} {
		if _, err := resolveMaxWidth(value, stdout); err == nil || !strings.Contains(err.Error(), "positive number or auto") {
			t.Errorf("resolveMaxWidth(%q) error = %v", value, err)
		}
	}
	if _, err := resolveMaxWidth("auto", stdout); err == nil || !strings.Contains(err.Error(), "requires stdout to be a terminal") {
		t.Errorf("non-terminal auto error = %v", err)
	}
}

func TestZshCompletionRegistersWhenSourced(t *testing.T) {
	var script strings.Builder
	if err := rootCmd.GenZshCompletion(&script); err != nil {
		t.Fatal(err)
	}
	// The #compdef header only registers scripts found on fpath by compinit.
	if !strings.Contains(script.String(), "\ncompdef _mermaid-ascii mermaid-ascii\n") {
		t.Fatal("sourcing the zsh script does not register completion for mermaid-ascii")
	}
}
