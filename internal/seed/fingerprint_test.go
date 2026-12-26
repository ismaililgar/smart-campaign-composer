package seed_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	"campaign-composer/internal/seed"
)

// wantFingerprint pins the data of every new installation: all fields of all
// people, including their events and order totals, for refDay.
const wantFingerprint = "81eb3a1f536332bae30eb37c37e99638ea0055f1611cc724570c017e7e7beb01"

func TestSeedDataIsUnchanged(t *testing.T) {
	// JSON names every field and quotes every string, so different data cannot
	// serialise to the same bytes. A new field changes the value too.
	data, err := json.Marshal(seed.Generate(refDay))
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprintf("%x", sha256.Sum256(data))
	if got != wantFingerprint {
		t.Errorf(`the generated seed data changed.
  got  %s
  want %s
If you did not mean to change it, revert the change to the generator.
If you did, do not edit the value along with the generator: with the user's
approval, set wantFingerprint to the new value in a separate "test:" commit
before the generator change (CLAUDE.md, "TDD"). Existing installations keep the
old data until "docker compose down -v".`, got, wantFingerprint)
	}
}
