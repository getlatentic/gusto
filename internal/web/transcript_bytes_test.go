package web

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/getlatentic/gusto/pkg/task"
)

// A step's place in the words is a byte offset into the transcript file. A stray byte that is not UTF-8 is dropped from the words,
// which moves every step after it one byte early.
func TestAStepKeepsItsPlaceAfterAByteThatIsNotUTF8(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	said := "Look \xff here. Then fix it. Done."
	at := strings.Index(said, "Then")
	if err := os.WriteFile(dir.OutFile("transcript.log"), []byte(said), 0o644); err != nil {
		t.Fatal(err)
	}
	steps := fmt.Sprintf("{\"tool\":\"read\",\"at\":%d,\"input\":{\"filePath\":\"a.txt\"}}\n", at)
	if err := os.WriteFile(dir.OutFile("commands.jsonl"), []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	got := timelineOf(dir)
	if len(got.Items) != 3 || got.Items[2].Text != "Then fix it. Done." {
		t.Errorf("the words after the step are %+v", got.Items)
	}
}

// The end of a long transcript is cut at a byte, which can fall inside a character: what a conversation shows of a reply is then
// not text.
func TestTheEndOfALongReplyStartsOnACharacter(t *testing.T) {
	dir := task.Dir(t.TempDir())
	if err := dir.Make(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir.OutFile("transcript.log"), []byte(strings.Repeat("é", 40*1024)+"a"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := said(dir); !utf8.ValidString(got) {
		t.Errorf("the reply starts %q, which is not valid UTF-8", got[:8])
	}
}
