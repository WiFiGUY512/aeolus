package radio

// Map is how a band's channels are laid out for the manager's channel map
// (0416): its 20 MHz channels in the rows the map draws them in, its blocks
// at each width over 20 MHz with each one's primary, and the channels the
// map marks. It is made from the same tables as Primary, Edges, Whole and
// Usable, which the agent's renderer keeps as these do, so a page draws
// what the APs run and keeps no channel rules of its own.
type Map struct {
	// Rows are the band's 20 MHz channels as the map draws them: 2.4 GHz's
	// 1–13 (a page leaves out 12 and 13 where the country has none), 5 GHz's
	// three stretches, 6 GHz's 1–233 in four rows, one to a 320 MHz block.
	Rows [][]int `json:"rows"`
	// Blocks are the band's blocks at each width over 20 MHz, as the
	// renderer takes them; none on 2.4 GHz.
	Blocks map[int][]Block `json:"blocks,omitempty"`
	PSC    []int           `json:"psc,omitempty"`   // 6 GHz's preferred scanning channels (0087)
	Radar  []int           `json:"radar,omitempty"` // 5 GHz's shared with radar, DFS (0071)
	Upper  []int           `json:"upper,omitempty"` // 5 GHz's upper channels, 165–177, which channel compatibility keeps radios off (0232)
}

// Block is a block of 20 MHz channels a radio at a width takes up: its
// lowest and highest channel, and the one it beacons on (0243, 0415).
type Block struct {
	Lo      int `json:"lo"`
	Hi      int `json:"hi"`
	Primary int `json:"primary"`
}

// MapOf is a band's Map; the zero Map for a band it does not know.
func MapOf(band string) Map {
	var m Map
	switch band {
	case "2g":
		m.Rows = [][]int{span(1, 13)}
	case "5g":
		m.Rows = [][]int{span(36, 64), span(100, 144), span(149, 177)}
		for _, c := range Channels5 {
			if radar(c, c) {
				m.Radar = append(m.Radar, c)
			}
			if Upper5(c) {
				m.Upper = append(m.Upper, c)
			}
		}
	case "6g":
		m.Rows = [][]int{span(1, 61), span(65, 125), span(129, 189), span(193, 233)}
		m.PSC = PSCOnly(Channels6)
	default:
		return m
	}
	for _, w := range Widths[band] {
		g, ok := groups(band, w)
		if !ok || w <= 20 {
			continue
		}
		if m.Blocks == nil {
			m.Blocks = map[int][]Block{}
		}
		for _, b := range g {
			m.Blocks[w] = append(m.Blocks[w], Block{Lo: b[0], Hi: b[1], Primary: blockPrimary(band, b)})
		}
	}
	return m
}

// span is the 20 MHz channels from lo to hi: every channel on 2.4 GHz,
// every fourth on 5 and 6 GHz.
func span(lo, hi int) []int {
	by := 4
	if hi <= 14 {
		by = 1
	}
	var out []int
	for c := lo; c <= hi; c += by {
		out = append(out, c)
	}
	return out
}
