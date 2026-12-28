package main

import (
	"archive/zip"
	"regexp"
	"runtime/debug"
	"strings"

	mecab "github.com/mattn/go-mecab-wasm2go"
)

// token is a word of a text and its part of speech.
type token struct {
	Surface  string
	Features []string
}

// tokenizer splits texts into words with the dictionary cmd/mecabdict made.
type tokenizer struct {
	tagger mecab.MeCab
}

// newTokenizer loads the dictionary from a zip file.
func newTokenizer(name string) (*tokenizer, error) {
	r, err := zip.OpenReader(name)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	tagger, err := mecab.NewFS(r, map[string]string{"dicdir": ".", "userdic": "user.dic"})
	if err != nil {
		return nil, err
	}
	// give what was allocated while loading back to the OS instead of letting
	// it sit in the heap.
	debug.FreeOSMemory()
	return &tokenizer{tagger: tagger}, nil
}

var reSpaces = regexp.MustCompile(`[\s　]+`)

// Tokenize returns the words of the text. MeCab skips spaces, but they matter
// here, so they are replaced by a full-width one, which is a word of its own
// or a part of one, as in "Do Nostr".
func (t *tokenizer) Tokenize(text string) ([]token, error) {
	lattice, err := mecab.NewLattice()
	if err != nil {
		return nil, err
	}
	defer lattice.Destroy()
	lattice.SetSentence(reSpaces.ReplaceAllString(text, "　"))
	if err := t.tagger.ParseLattice(lattice); err != nil {
		return nil, err
	}
	var tokens []token
	for node := lattice.BOSNode().Next(); node.Stat() != mecab.EOSNode; node = node.Next() {
		tokens = append(tokens, token{
			Surface:  strings.ReplaceAll(node.Surface(), "　", " "),
			Features: strings.Split(node.Feature(), ","),
		})
	}
	return tokens, nil
}
