package radio

import (
	"slices"
	"testing"
)

// A band's Map (0416) is the manager's own tables: every block it lists is
// one Primary, Edges and Whole take, with the primary Primary gives, and its
// rows hold the band's channels once each.
func TestMapOf(t *testing.T) {
	for _, band := range []string{"2g", "5g", "6g"} {
		m := MapOf(band)
		var all []int
		for _, r := range m.Rows {
			all = append(all, r...)
		}
		want := map[string][]int{"2g": span(1, 13), "5g": Channels5, "6g": Channels6}[band]
		if !slices.Equal(all, want) {
			t.Errorf("%s rows %v, want %v", band, all, want)
		}
		for w, blocks := range m.Blocks {
			g, _ := groups(band, w)
			if len(blocks) != len(g) {
				t.Errorf("%s at %d: %d blocks, the tables have %d", band, w, len(blocks), len(g))
			}
			for _, b := range blocks {
				// A block's primary, set as the channel, is that block's
				// primary, and the radio is on that block.
				if p := Primary(band, b.Primary, w); p != b.Primary {
					t.Errorf("%s at %d: block %d-%d primary %d renders as %d", band, w, b.Lo, b.Hi, b.Primary, p)
				}
				lo, hi := Edges(band, b.Primary, w)
				if wlo, _ := Edges(band, b.Lo, 20); lo != wlo {
					t.Errorf("%s at %d: block %d-%d, its primary's block starts at %d MHz", band, w, b.Lo, b.Hi, lo)
				}
				if _, whi := Edges(band, b.Hi, 20); hi != whi {
					t.Errorf("%s at %d: block %d-%d, its primary's block ends at %d MHz", band, w, b.Lo, b.Hi, hi)
				}
			}
		}
	}
	if m := MapOf("2g"); m.Blocks != nil || m.PSC != nil {
		t.Errorf("2.4 GHz has no blocks or preferred scanning channels: %+v", m)
	}
	five := MapOf("5g")
	if len(five.Radar) != 16 || five.Radar[0] != 52 || five.Radar[15] != 144 {
		t.Errorf("5 GHz radar %v", five.Radar)
	}
	if !slices.Equal(five.Upper, []int{165, 169, 173, 177}) {
		t.Errorf("5 GHz upper %v", five.Upper)
	}
	six := MapOf("6g")
	if len(six.PSC) != 15 {
		t.Errorf("6 GHz psc %v", six.PSC)
	}
	// At 320 MHz, the four blocks OpenWrt makes (0415), 161–221 on 197.
	if got := six.Blocks[320]; !slices.Equal(got, []Block{{1, 61, 5}, {65, 125, 69}, {129, 189, 133}, {161, 221, 197}}) {
		t.Errorf("6 GHz at 320: %v", got)
	}
	if MapOf("60g").Rows != nil {
		t.Error("a band it does not know has no map")
	}
}
