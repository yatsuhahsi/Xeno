package main

import "testing"

func TestDeepBoundRestoresState(t *testing.T) {
	old := deepSearchLimit
	ok := boundedDeep(2, 1, func() { countDeepWork(); countDeepWork() })
	if ok || deepFinalActive || deepSearchLimit != old || deepActions != nil || deepEffects != nil || deepWorkLimit != 0 {
		t.Fatal("search scope not restored")
	}
	if !boundedDeep(2, 1, func() { countDeepWork() }) {
		t.Fatal("unexpected abort")
	}
}
