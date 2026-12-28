// Command mecabdict builds the dictionary of nostr-buzzword, for MeCab.
//
// It converts the ipa-neologd dictionary of kagome and userdic.txt, so that
// the words and their costs are the same as with kagome, and compiles them
// with mecab-dict-index into a zip file. Of the features it keeps only the
// first two, the part of speech, which is all nostr-buzzword looks at. That
// saves a third of the memory. It needs the mecab-utils and mecab-ipadic
// packages of Debian.
package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ikawaha/kagome-dict-ipa-neologd"
	"github.com/ikawaha/kagome-dict/dict"
	"golang.org/x/text/encoding/japanese"
)

const (
	// 名詞,固有名詞,一般 in left-id.def and right-id.def
	userContext = 1288

	// kagome has no costs for the words of a user dictionary, it always
	// prefers them.
	userCost = 4000

	// the columns to keep: part of speech and its first subdivision
	numColumns = 2
)

func main() {
	index := flag.String("index", "/usr/lib/mecab/mecab-dict-index", "path to mecab-dict-index")
	ipadic := flag.String("ipadic", "/usr/share/mecab/dic/ipadic", "source directory of the IPA dictionary, in EUC-JP")
	userdic := flag.String("userdic", "userdic.txt", "user dictionary of kagome")
	out := flag.String("out", "dic.zip", "output file")
	flag.Parse()

	if err := build(*index, *ipadic, *userdic, *out); err != nil {
		log.Fatal(err)
	}
}

func build(index, ipadic, userdic, out string) error {
	tmp, err := os.MkdirTemp("", "mecabdict-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	dic := filepath.Join(tmp, "dic")
	if err := os.Mkdir(dic, 0o755); err != nil {
		return err
	}

	// The definitions of the IPA dictionary are those of NEologd, too.
	for _, name := range []string{
		"char.def", "unk.def", "feature.def", "left-id.def", "right-id.def",
		"pos-id.def", "rewrite.def", "matrix.def", "dicrc",
	} {
		b, err := os.ReadFile(filepath.Join(ipadic, name))
		if err != nil {
			return err
		}
		if b, err = japanese.EUCJP.NewDecoder().Bytes(b); err != nil {
			return fmt.Errorf("%v: %w", name, err)
		}
		switch name {
		case "dicrc":
			// the charset of the definitions
			b = bytes.ReplaceAll(b, []byte("EUC-JP"), []byte("UTF-8"))
		case "char.def":
			// A full-width space is a symbol in the IPA dictionary, and
			// MeCab makes one word of the symbols in a row. Keep it apart,
			// so that the end of a line stays a word of its own.
			b = append(b, "\nFULLSPACE 0 0 0\n0x3000 FULLSPACE\n"...)
			// Unknown words of Chinese characters have up to two of them.
			// kagome makes only those of one, which is better for 爆上がり:
			// 爆/上がり, not 爆上/が/りし.
			kanji := regexp.MustCompile(`(?m)^(KANJI\s+0 0) 2\b`)
			if !kanji.Match(b) {
				return errors.New("unexpected definition of KANJI in " + name)
			}
			b = kanji.ReplaceAll(b, []byte("$1 1"))
		case "unk.def":
			b = append(b, "FULLSPACE,9,9,8903,記号,空白,*,*,*,*,*\n"...)
		}
		if err := os.WriteFile(filepath.Join(tmp, name), b, 0o644); err != nil {
			return err
		}
		if name == "dicrc" {
			if err := os.WriteFile(filepath.Join(dic, name), b, 0o644); err != nil {
				return err
			}
		}
	}

	if err := writeFile(filepath.Join(tmp, "neologd.csv"), writeSystem); err != nil {
		return err
	}
	if err := run(index, "-d", tmp, "-o", dic, "-f", "utf8", "-t", "utf8"); err != nil {
		return err
	}
	if err := shareFeatures(filepath.Join(dic, "sys.dic")); err != nil {
		return err
	}

	csv := filepath.Join(tmp, "user.csv")
	if err := writeFile(csv, func(w *bufio.Writer) error { return writeUser(w, userdic) }); err != nil {
		return err
	}
	if err := run(index, "-d", tmp, "-u", filepath.Join(dic, "user.dic"), "-f", "utf8", "-t", "utf8", csv); err != nil {
		return err
	}
	return writeFile(out, func(w *bufio.Writer) error {
		zw := zip.NewWriter(w)
		if err := zw.AddFS(os.DirFS(dic)); err != nil {
			return err
		}
		return zw.Close()
	})
}

func run(name string, args ...string) error {
	if b, err := exec.Command(name, args...).CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %w: %s", name, err, b[max(0, len(b)-1000):])
	}
	return nil
}

func writeFile(name string, write func(w *bufio.Writer) error) error {
	f, err := os.Create(name)
	if err != nil {
		return err
	}
	defer f.Close()
	w := bufio.NewWriterSize(f, 1<<20)
	if err := write(w); err != nil {
		return err
	}
	if err := w.Flush(); err != nil {
		return err
	}
	return f.Close()
}

// surface returns the word as it is in the text nostr-buzzword analyzes. MeCab
// skips spaces, so they are replaced by full-width ones, which are words.
func surface(s string) string {
	return strings.ReplaceAll(s, " ", "　")
}

func quote(s string) string {
	if strings.ContainsAny(s, `,"`) {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func writeRow(w io.Writer, word string, left, right, cost int, features []string) {
	fmt.Fprintf(w, "%s,%d,%d,%d", quote(surface(word)), left, right, cost)
	for _, f := range features {
		fmt.Fprintf(w, ",%s", quote(f))
	}
	fmt.Fprintln(w)
}

// writeSystem writes all words of ipa-neologd.
func writeSystem(w *bufio.Writer) error {
	d := ipaneologd.Dict()
	da := d.Index.Da
	rows, written := 0, 0

	type word struct {
		left, right int
		pos, sub    string
	}
	emit := func(surface string, id int) error {
		// Words which differ only in what is dropped are the same word now,
		// and only the cheapest can be in a result.
		var words []word
		costs := map[word]int{}
		for i := id; i <= id+int(d.Index.Dup[int32(id)]); i++ {
			pos := d.POSTable.POSs[i]
			if len(pos) < numColumns {
				return fmt.Errorf("unexpected number of columns of %q: %v", surface, len(pos))
			}
			m := d.Morphs[i]
			k := word{int(m.LeftID), int(m.RightID), d.POSTable.NameList[pos[0]], d.POSTable.NameList[pos[1]]}
			cost, ok := costs[k]
			if !ok {
				words = append(words, k)
			}
			if !ok || int(m.Weight) < cost {
				costs[k] = int(m.Weight)
			}
			rows++
		}
		for _, k := range words {
			writeRow(w, surface, k.left, k.right, costs[k], []string{k.pos, k.sub})
			written++
		}
		return nil
	}

	// The words are only in the double array: walk through it. A word ends
	// with a NUL, whose node has the negated id.
	var walk func(p int, key []byte) error
	walk = func(p int, key []byte) error {
		for ch := range 256 {
			q := int(da[p].Base) + ch
			if q < 0 || q >= len(da) || q == p || int(da[q].Check) != p {
				continue
			}
			var err error
			if ch != 0 {
				err = walk(q, append(key, byte(ch)))
			} else if da[q].Base <= 0 {
				err = emit(string(key), int(-da[q].Base))
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(0, nil); err != nil {
		return err
	}
	if rows != len(d.Morphs) {
		return fmt.Errorf("found %v words of %v", rows, len(d.Morphs))
	}
	log.Printf("system dictionary: %v words, %v without duplicates", rows, written)
	return nil
}

// writeUser writes the words of a user dictionary of kagome, with its
// part of speech.
func writeUser(w *bufio.Writer, name string) error {
	f, err := os.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	records, err := dict.NewUserDicRecords(f)
	if err != nil {
		return err
	}
	for _, r := range records {
		writeRow(w, r.Text, userContext, userContext, userCost, []string{r.Pos, "*"})
	}
	log.Println("user dictionary:", len(records), "words")
	return nil
}

// shareFeatures rewrites a compiled dictionary so that words with the same
// features share them. mecab-dict-index writes them once for each word.
func shareFeatures(name string) error {
	const (
		magicID    = 0xef718f77
		headerSize = 72
		tokenSize  = 16
	)
	b, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	le := binary.LittleEndian
	if len(b) < headerSize || le.Uint32(b)^magicID != uint32(len(b)) {
		return errors.New("not a dictionary of MeCab: " + name)
	}
	tokens := headerSize + int(le.Uint32(b[24:]))
	features := tokens + int(le.Uint32(b[28:]))
	if features+int(le.Uint32(b[32:])) != len(b) {
		return errors.New("unexpected size: " + name)
	}

	offsets := map[string]uint32{}
	var shared []byte
	for t := tokens; t < features; t += tokenSize {
		s := b[features+int(le.Uint32(b[t+8:])):]
		s = s[:bytes.IndexByte(s, 0)+1]
		p, ok := offsets[string(s)]
		if !ok {
			p = uint32(len(shared))
			offsets[string(s)] = p
			shared = append(shared, s...)
		}
		le.PutUint32(b[t+8:], p)
	}
	before := len(b)
	b = append(b[:features], shared...)
	le.PutUint32(b[32:], uint32(len(shared)))
	le.PutUint32(b, uint32(len(b))^magicID)
	log.Printf("%v: %vMB to %vMB", name, before>>20, len(b)>>20)
	return os.WriteFile(name, b, 0o644)
}
