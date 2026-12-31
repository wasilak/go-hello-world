package main

import (
	"slices"
	"testing"
)

func TestRedactKeysParsesTheFlag(t *testing.T) {
	cases := map[string][]string{
		"":                        nil,
		"password":                {"password"},
		" Authorization , Cookie": {"authorization", "cookie"},
		"a,,b,":                   {"a", "b"},
	}

	for in, want := range cases {
		if got := redactKeys(in); !slices.Equal(got, want) {
			t.Errorf("redactKeys(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestNewCache(t *testing.T) {
	if c, err := newCache(t.Context(), "", "", "1m"); c != nil || err != nil {
		t.Errorf("empty type = %v, %v; the cache is optional and off by default", c, err)
	}

	if _, err := newCache(t.Context(), "bogus", "", "1m"); err == nil {
		t.Error("an unknown type must be an error")
	}

	c, err := newCache(t.Context(), "memory", "", "1m")
	if err != nil || c == nil {
		t.Fatalf("memory = %v, %v", c, err)
	}
	_ = c.Close()
}
