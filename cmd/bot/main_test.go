package main

import "testing"

func TestOwner(t *testing.T) {
	if !authorizedOwner([]int64{3}, 3, "test") || authorizedOwner(nil, 3, "test") || authorizedOwner([]int64{3, 4}, 3, "test") || authorizedOwner([]int64{3}, 4, "test") || authorizedOwner([]int64{3}, 3, " ") {
		t.Fatal("owner check")
	}
}
