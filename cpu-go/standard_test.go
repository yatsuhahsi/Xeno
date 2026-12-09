package main

import (
	"encoding/json"
	"os"
	"testing"
)

func TestStandardOLD3(t *testing.T) {
	for _, name := range []string{"candidate_A.json", "candidate_standard.json"} {
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var want Config
		if err := json.Unmarshal(data, &want); err != nil {
			t.Fatal(err)
		}
		if standard != want {
			t.Fatalf("standard mismatch for %s: got %+v want %+v", name, standard, want)
		}
	}
	if standard == (Config{.66, .75, 1, 1, 1, 1, .90}) {
		t.Fatal("old defaults still active")
	}
}
