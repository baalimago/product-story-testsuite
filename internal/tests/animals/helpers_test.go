package animals

import (
	"testing"

	"github.com/baalimago/product-story-testsuite/internal/suite"
)

// Every run books the same nights: nothing carries over from the last one.
func TestResetStartsTheNightsAgain(t *testing.T) {
	suite.Reset()
	first := nights(0, 1)
	for range 50 {
		nights(0, 1)
		uniq("x")
	}
	suite.Reset()
	if again := nights(0, 1); !again.start.Equal(first.start) {
		t.Errorf("after a reset the first stay starts %s, want %s", date(again.start), date(first.start))
	}
}

// A run books far fewer nights than the helpers' vaccinations cover: here
// forty rounds' worth, where a run of every 3.x and 4.x version with all
// its fix rounds is twenty.
func TestStaysEndBeforeVaccinationsDo(t *testing.T) {
	suite.Reset()
	defer suite.Reset()
	var last stay
	for range 40 * 200 {
		last = nights(0, 30)
	}
	if !last.end.Before(vaccinatedUntil) {
		t.Errorf("stays reach %s, past the vaccinations' %s", date(last.end), date(vaccinatedUntil))
	}
}
