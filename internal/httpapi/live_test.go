package httpapi

import (
	"testing"

	"campaign-composer/internal/content"
)

// Rows 4, 6: a production past its time can still run when the next one starts.
// Its end neither ends the stream of the next one nor changes its texts.
func TestAnEarlierProductionLeavesTheNextOneAlone(t *testing.T) {
	live := newLiveTexts()
	showOld, endOld := live.begin(1)
	reader := live.of(1)
	showNew, endNew := live.begin(1)
	showNew(content.Texts{SMS: "yeni"})
	showOld(content.Texts{SMS: "eski"})
	endOld()
	if _, done, _ := live.now(reader); !done {
		t.Error("a reader of the earlier production is not told its end")
	}
	next := live.of(1)
	if next == nil {
		t.Fatal("the next production has no texts any more")
	}
	if texts, done, _ := live.now(next); done || texts.SMS != "yeni" {
		t.Errorf("the next production shows %+v, ended %v", texts, done)
	}
	endNew()
	if live.of(1) != nil {
		t.Error("texts stay in memory after the last production")
	}
}
