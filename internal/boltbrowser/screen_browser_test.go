package boltbrowser

import (
	"reflect"
	"strings"
	"testing"

	termboxUtil "github.com/br0xen/termbox-util"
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

// Content whose wrapped rows fit the viewport snaps to zero regardless
// of the incoming offset.
func TestScrollRowsFittingContentSnapsToZero(t *testing.T) {
	buf := []Line{{"one", 1, 2}, {"two", 1, 2}, {"three", 1, 2}}
	for _, offset := range []int{0, 3, 20} {
		rows, off := scrollRows(buf, 20, 10, offset)
		if off != 0 {
			t.Errorf("offset %d: snapped to %d, want 0 (content fits)", offset, off)
		}
		if len(rows) != 3 {
			t.Errorf("offset %d: rows = %d, want 3", offset, len(rows))
		}
	}
}

func TestScrollRowsReturnsAtMostCapacity(t *testing.T) {
	buf := []Line{
		{strings.Repeat("a", 200), 1, 2}, // wraps to ~10 rows at width 20
		{strings.Repeat("b", 200), 3, 4},
	}
	rows, _ := scrollRows(buf, 20, 5, 0)
	if len(rows) > 5 {
		t.Fatalf("rows = %d, want <= capacity 5", len(rows))
	}
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want exactly the full page 5", len(rows))
	}
}

func TestScrollRowsCapacityZeroIsNoOp(t *testing.T) {
	buf := []Line{{"some content", 1, 2}}
	rows, offset := scrollRows(buf, 20, 0, 7)
	if len(rows) != 0 {
		t.Fatalf("rows = %d, want 0 at capacity zero", len(rows))
	}
	if offset != 7 {
		t.Fatalf("offset = %d, want 7 (untouched at capacity zero)", offset)
	}
}

// Dead-scroll regression: few logical lines whose wrapped rows overflow
// the capacity. A page move must land past the top - the earlier logic
// pinned the offset to zero here - and the returned page must be the
// partial tail, with colors riding along from each source logical line.
func TestScrollRowsWrappedOverflowIsScrollable(t *testing.T) {
	fg, bg := termbox.Attribute(11), termbox.Attribute(12)
	tailFg, tailBg := termbox.Attribute(21), termbox.Attribute(22)
	buf := []Line{
		{strings.Repeat("x", 500), fg, bg}, // 9 wrapped rows at width 58
		{"tail", tailFg, tailBg},           // distinct colors prove source-line mapping
	}
	rows, off := scrollRows(buf, 58, 9, 9) // page down from the top
	if off <= 0 {
		t.Fatalf("offset = %d, want positive (total 10 - capacity 9)", off)
	}
	if off != 1 {
		t.Errorf("offset = %d, want 1", off)
	}
	if len(rows) != 9 {
		t.Fatalf("rows = %d, want the full page 9", len(rows))
	}
	for i, r := range rows[:8] {
		if r.Fg != fg || r.Bg != bg {
			t.Errorf("row %d: colors not carried from the wrapped source line", i)
		}
	}
	if rows[8].Text != "tail" || rows[8].Fg != tailFg || rows[8].Bg != tailBg {
		t.Errorf("last row = %+v, want the tail line with its own colors", rows[8])
	}
}

// Clamp semantics: an offset past the end snaps to total - capacity, and
// a page landing near the tail settles on the last full page.
func TestScrollRowsOvershootSnapsToLastFullPage(t *testing.T) {
	six := []Line{
		{"r1", 1, 2}, {"r2", 1, 2}, {"r3", 1, 2},
		{"r4", 1, 2}, {"r5", 1, 2}, {"r6", 1, 2},
	}
	// total 6, capacity 4: the last full page starts at r3
	for _, offset := range []int{4, 20} {
		rows, off := scrollRows(six, 40, 4, offset)
		if off != 2 {
			t.Errorf("from %d: offset = %d, want 2 (total 6 - capacity 4)", offset, off)
		}
		if len(rows) != 4 || rows[0].Text != "r3" || rows[3].Text != "r6" {
			t.Errorf("from %d: got %d rows starting %q, want the last full page r3..r6",
				offset, len(rows), rows[0].Text)
		}
	}
}

// End-to-end: the real key handler and draw path with an injected size.
// Data resolves through the package-global memBolt, so screen.db stays
// nil on purpose - failing loudly here guards against the draw path
// drifting away from the scroll core.
func TestRightPaneScrollEndToEnd(t *testing.T) {
	oldMemBolt := memBolt
	t.Cleanup(func() { memBolt = oldMemBolt })

	bucket := BoltBucket{name: "fixtureBucket"}
	pair := BoltPair{key: "longKey", val: strings.Repeat("x", 500), parent: &bucket}
	bucket.pairs = append(bucket.pairs, pair)
	memBolt = &BoltDB{buckets: []BoltBucket{bucket}}

	screen := BrowserScreen{
		mode:         modeBrowse,
		currentPath:  []string{"fixtureBucket", "longKey"},
		sizeProvider: func() (int, int) { return 120, 12 },
	}
	style := defaultStyle()

	// Priming draw: assigns the capacity (height 12 - 3 = 9) inside the
	// w > 80 gate; without it PgDn would add zero.
	screen.drawRightPane(style)
	if got := screen.rightViewPort.numberOfRows; got != 9 {
		t.Fatalf("priming draw: numberOfRows = %d, want 9", got)
	}

	screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgdn})
	if got := screen.rightViewPort.scrollRow; got != 9 {
		t.Fatalf("after PgDn: scrollRow = %d, want 9 (one capacity)", got)
	}

	// Redraw: the walk exhausts at 11 wrapped rows (2 header lines plus
	// 9 wrapped value rows), so the offset snaps to 11 - 9 = 2.
	screen.drawRightPane(style)
	if got := screen.rightViewPort.scrollRow; got != 2 {
		t.Fatalf("after redraw: scrollRow = %d, want 2 (total 11 - capacity 9)", got)
	}
}

func TestResetRightPaneScrollOnItemChange(t *testing.T) {
	tests := []struct {
		name           string
		lastBuiltPath  []string
		currentPath    []string
		scrollRow      int
		wantScrollRow  int
		wantRemembered []string
	}{
		{
			name:           "different item zeroes offset and remembers new path",
			lastBuiltPath:  []string{"bucket", "pairA"},
			currentPath:    []string{"bucket", "pairB"},
			scrollRow:      9,
			wantScrollRow:  0,
			wantRemembered: []string{"bucket", "pairB"},
		},
		{
			name:           "same item preserves offset and remembered path",
			lastBuiltPath:  []string{"bucket", "pairA"},
			currentPath:    []string{"bucket", "pairA"},
			scrollRow:      7,
			wantScrollRow:  7,
			wantRemembered: []string{"bucket", "pairA"},
		},
		{
			name:           "first draw (empty remembered path) counts as change",
			lastBuiltPath:  nil,
			currentPath:    []string{"bucket"},
			scrollRow:      5,
			wantScrollRow:  0,
			wantRemembered: []string{"bucket"},
		},
		{
			name:           "both paths empty means no selection, no reset",
			lastBuiltPath:  nil,
			currentPath:    nil,
			scrollRow:      4,
			wantScrollRow:  4,
			wantRemembered: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := BrowserScreen{
				currentPath:   tt.currentPath,
				rightViewPort: ViewPort{scrollRow: tt.scrollRow},
			}
			screen.lastBuiltPath = tt.lastBuiltPath

			screen.resetRightPaneScrollOnItemChange()

			if got := screen.rightViewPort.scrollRow; got != tt.wantScrollRow {
				t.Errorf("scrollRow = %d, want %d", got, tt.wantScrollRow)
			}
			if got := screen.lastBuiltPath; !reflect.DeepEqual(got, tt.wantRemembered) {
				t.Errorf("lastBuiltPath = %v, want %v", got, tt.wantRemembered)
			}
		})
	}
}

func TestBrowseKeyEventScrollDownOneRow(t *testing.T) {
	screen := BrowserScreen{mode: modeBrowse}
	screen.rightViewPort.scrollRow = 4

	screen.handleKeyEvent(termbox.Event{Ch: 'J'})

	if got := screen.rightViewPort.scrollRow; got != 5 {
		t.Errorf("after J: scrollRow = %d, want 5", got)
	}
}

func TestBrowseKeyEventScrollUpOneRow(t *testing.T) {
	screen := BrowserScreen{mode: modeBrowse}
	screen.rightViewPort.scrollRow = 4

	screen.handleKeyEvent(termbox.Event{Ch: 'K'})

	if got := screen.rightViewPort.scrollRow; got != 3 {
		t.Errorf("after K: scrollRow = %d, want 3", got)
	}
}

func TestBrowseKeyEventScrollUpFloorsAtZero(t *testing.T) {
	screen := BrowserScreen{mode: modeBrowse}

	screen.handleKeyEvent(termbox.Event{Ch: 'K'})

	if got := screen.rightViewPort.scrollRow; got != 0 {
		t.Errorf("after K at top: scrollRow = %d, want 0", got)
	}
}

// Page keys must be inert outside browse mode. Each non-browse mode needs
// its modal present: the mode handlers dereference it on every event.
func TestPageKeysInertOutsideBrowseMode(t *testing.T) {
	tests := []struct {
		name string
		mode BrowserMode
		prep func(*BrowserScreen)
	}{
		{
			name: "change-value mode (input modal)",
			mode: modeChangeVal,
			prep: func(s *BrowserScreen) {
				s.inputModal = termboxUtil.CreateInputModal("", 0, 0, 20, 5, termbox.ColorWhite, termbox.ColorBlack)
			},
		},
		{
			name: "delete mode (confirm modal)",
			mode: modeDelete,
			prep: func(s *BrowserScreen) {
				s.confirmModal = termboxUtil.CreateConfirmModal("", 0, 0, 20, 5, termbox.ColorWhite, termbox.ColorBlack)
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			screen := BrowserScreen{mode: tt.mode}
			tt.prep(&screen)
			screen.rightViewPort.scrollRow = 7
			// Nonzero capacity so a mis-routed page key would observably
			// move the offset instead of adding zero.
			screen.rightViewPort.numberOfRows = 10

			screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgdn})
			if got := screen.rightViewPort.scrollRow; got != 7 {
				t.Errorf("after PgDn in %s: scrollRow = %d, want 7", tt.name, got)
			}
			screen.handleKeyEvent(termbox.Event{Key: termbox.KeyPgup})
			if got := screen.rightViewPort.scrollRow; got != 7 {
				t.Errorf("after PgUp in %s: scrollRow = %d, want 7", tt.name, got)
			}
		})
	}
}
