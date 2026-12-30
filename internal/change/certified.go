package change

import (
	"errors"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// CertifiedPath is the Locations field that, off, lets one AP's 5 GHz radio
// use the channels and widths its model is not certified for (0478).
const CertifiedPath hierarchy.Path = "radio.5g.certified"

// ErrCertifiedAP refuses it anywhere but on an AP: it is a choice about one
// box, made with that box in mind.
var ErrCertifiedAP = errors.New("certified channels are one AP's own choice: set radio.5g.certified on the AP, not on a site")
