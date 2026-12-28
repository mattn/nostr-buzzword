package main

import (
	"os"
	"slices"
	"testing"

	"github.com/nbd-wtf/go-nostr"
)

// TestCollectWords needs the dictionary cmd/mecabdict made.
func TestCollectWords(t2 *testing.T) {
	name := env("DICT", "dic.zip")
	if _, err := os.Stat(name); err != nil {
		t2.Skip(err)
	}
	var err error
	if t, err = newTokenizer(name); err != nil {
		t2.Fatal(err)
	}
	skipNip05 = true
	for _, tt := range []struct {
		text string
		want []string
	}{
		{"技術書典に行く", []string{"技術書典"}},
		{"Do Nostr しよう", []string{"Do Nostr"}},
		{"Nostr Advent Tree 2026 を見る", []string{"Nostr Advent Tree 2026"}},
		// 爆 is not in the dictionary
		{"電気代が爆上がりしたと思う", []string{"電気代", "爆上がり"}},
		// the line break is a word, even after a symbol
		{"(4/4)\n続きはこちら", []string{"続き"}},
	} {
		words = nil
		collectWords(&nostr.Event{Content: tt.text, CreatedAt: nostr.Now()})
		var got []string
		for _, w := range words {
			got = append(got, w.Content)
		}
		if !slices.Equal(got, tt.want) {
			t2.Errorf("%q: got %q, want %q", tt.text, got, tt.want)
		}
	}
}
