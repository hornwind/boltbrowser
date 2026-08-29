package boltbrowser

import (
	"strings"
	"testing"

	"github.com/nsf/termbox-go"
)

func TestBrowseKeyEventPageScrollDown(t *testing.T) {
	screen := BrowserScreen{mode: modeBrowse}
	screen.rightViewPort.numberOfRows = 10

	screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgdn})

	if got := screen.rightViewPort.scrollRow; got != 10 {
		t.Errorf("after PgDn: scrollRow = %d, want 10", got)
	}
}

func TestBrowseKeyEventPageScrollUp(t *testing.T) {
	screen := BrowserScreen{mode: modeBrowse}
	screen.rightViewPort.numberOfRows = 10
	screen.rightViewPort.scrollRow = 10

	screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgup})

	if got := screen.rightViewPort.scrollRow; got != 0 {
		t.Errorf("after PgUp: scrollRow = %d, want 0", got)
	}
}

func TestBrowseKeyEventPageScrollUpClampsAtTop(t *testing.T) {
	screen := BrowserScreen{mode: modeBrowse}
	screen.rightViewPort.numberOfRows = 10
	screen.rightViewPort.scrollRow = 5

	screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgup})

	if got := screen.rightViewPort.scrollRow; got != 0 {
		t.Errorf("after PgUp past top: scrollRow = %d, want 0", got)
	}
}

func TestBrowseKeyEventPageScrollDownTwice(t *testing.T) {
	screen := BrowserScreen{mode: modeBrowse}
	screen.rightViewPort.numberOfRows = 10

	screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgdn})
	screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgdn})

	if got := screen.rightViewPort.scrollRow; got != 20 {
		t.Errorf("after 2x PgDn: scrollRow = %d, want 20", got)
	}
}

func TestWrapPaneLines(t *testing.T) {
	short := Line{"short line", termbox.ColorWhite, termbox.ColorBlue}
	long := Line{strings.Repeat("a", 45), termbox.ColorRed, termbox.ColorBlack}

	// Lines shorter than maxWidth come back unchanged
	got := wrapPaneLines([]Line{short}, 20)
	if len(got) != 1 || got[0].Text != short.Text {
		t.Errorf("short line changed: %+v", got)
	}

	// A long line splits into pieces no wider than maxWidth
	got = wrapPaneLines([]Line{long}, 20)
	if len(got) < 2 {
		t.Fatalf("long line not split: %+v", got)
	}
	for i, l := range got {
		if len(l.Text) > 20 {
			t.Errorf("row %d: len = %d, want <= 20", i, len(l.Text))
		}
		if l.Fg != long.Fg || l.Bg != long.Bg {
			t.Errorf("row %d: colors not preserved", i)
		}
	}
}
