package utils_test

import (
	"testing"

	"github.com/gabehf/koito/internal/utils"
	"github.com/stretchr/testify/assert"
)

func TestSplitFeaturing(t *testing.T) {
	for _, tc := range []struct {
		title, base string
		featured    []string
	}{
		{"Kundalini (Ft. The Pretty Wild)", "Kundalini", []string{"the pretty wild"}},
		{"Kundalini", "Kundalini", nil},
		{"Paper Heart (Ft. Matt McAndrew) (Live)", "Paper Heart (Live)", []string{"matt mcandrew"}},
		{"Burial Plot (Acoustic) (Ft. Caleb Shomo)", "Burial Plot (Acoustic)", []string{"caleb shomo"}},
		{"Kingslayer [feat. BABYMETAL]", "Kingslayer", []string{"babymetal"}},
		{"Song (featuring Someone Else)", "Song", []string{"someone else"}},
		{"Song (feat Someone)", "Song", []string{"someone"}},
		{"Song (feat. X (of Y))", "Song", []string{"x (of y)"}},
		{"Song (Ft. A & B, C and D)", "Song", []string{"a", "b", "c", "d"}},
		{"Song feat. Someone", "Song", []string{"someone"}},
		{"Song ft. Someone", "Song", []string{"someone"}},
		{"Song featuring Someone", "Song", []string{"someone"}},
		{"Song (Ft. Someone) ", "Song", []string{"someone"}},
		{"Song feat. X (Live)", "Song (Live)", []string{"x"}},
		{"Song ft. A & B [Remix]", "Song [Remix]", []string{"a", "b"}},
		// Not credits.
		{"Song (With Strings)", "Song (With Strings)", nil},
		{"Left Feet Dancing", "Left Feet Dancing", nil},
		{"A Feat Of Strength", "A Feat Of Strength", nil},
		{"Craft (Live)", "Craft (Live)", nil},
		{"Featherweight", "Featherweight", nil},
		{"Gift (Featurette Edit)", "Gift (Featurette Edit)", nil},
		{"(Ft. Someone)", "(Ft. Someone)", nil},
		{"  Spaced   Title  ", "Spaced Title", nil},
	} {
		base, featured := utils.SplitFeaturing(tc.title)
		assert.Equal(t, tc.base, base, tc.title)
		assert.Equal(t, tc.featured, featured, tc.title)
	}
}
