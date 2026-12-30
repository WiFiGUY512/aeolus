package change

import (
	"errors"

	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// CertifiedPath is the Locations field that, off, lets an AP's 5 GHz radio
// use the channels and widths its model is not certified for (0478). An AP
// has it of its own, or from the template its model takes (0479).
const CertifiedPath hierarchy.Path = "radio.5g.certified"

// ErrCertifiedAP refuses it on a site, which holds APs of every model: it is
// a choice about one box, or one model.
var ErrCertifiedAP = errors.New("certified channels are a choice about one AP or one model: set radio.5g.certified on the AP or in an AP template, not on a site")
