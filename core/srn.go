package core

import (
	"strings"

	"github.com/sacloud/sacloud-sdk-go/srn"
)

// srnLocationPrefix precedes the zone or region code in an SRN's location
// ("sakura-is1c", "sakura-is1").
const srnLocationPrefix = "sakura-"

// FormatSRN builds the SRN of a resource of the given type in a zone or
// region, given by its code ("is1c", "is1").
func FormatSRN(location, resource, id string) string {
	return srn.SRN{Version: 1, Location: srnLocationPrefix + location, Resource: resource, ID: id}.String()
}

// SRNLocationCode returns the zone or region code of a parsed SRN's location,
// and false when the location is not of the "sakura-<code>" form.
func SRNLocationCode(s srn.SRN) (string, bool) {
	code, ok := strings.CutPrefix(s.Location, srnLocationPrefix)
	return code, ok && code != ""
}
