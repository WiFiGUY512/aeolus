package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/WiFiGUY512/aeolus/internal/access"
	"github.com/WiFiGUY512/aeolus/internal/change"
	"github.com/WiFiGUY512/aeolus/internal/hierarchy"
)

// What most handlers ask of a request first: a number from its query, the
// AP it names, the APs the caller may view, and what to call a node. Each
// handler still reckons its window from its own time.Now().

// intParam is the whole number the query names, from 1 to most, or def
// where it is not given: a 400 for anything else.
func intParam(r *http.Request, name string, def, most int) (int, error) {
	q := r.URL.Query().Get(name)
	if q == "" {
		return def, nil
	}
	n, err := strconv.Atoi(q)
	if err != nil || n < 1 || n > most {
		return 0, badRequest("%s: from 1 to %d", name, most)
	}
	return n, nil
}

// pageOf is the part of a list a request asks for: ?limit=, how many, 100
// unless set and at most 500; ?offset=, how many to pass over, none unless
// set; and ?q=, what to find, trimmed and in lower case, of at most 64
// characters. A 400 for anything else.
func pageOf(r *http.Request) (limit, offset int, find string, err error) {
	q := r.URL.Query()
	limit = 100
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 500 {
			return 0, 0, "", badRequest("limit: from 1 to 500")
		}
		limit = n
	}
	if v := q.Get("offset"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return 0, 0, "", badRequest("offset: 0 or more")
		}
		offset = n
	}
	find = strings.ToLower(strings.TrimSpace(q.Get("q")))
	if len(find) > 64 {
		return 0, 0, "", badRequest("q: at most 64 characters")
	}
	return limit, offset, find, nil
}

// hoursOf is ?hours=, from 1 to most, def unless set.
func hoursOf(r *http.Request, def, most int) (int, error) {
	return intParam(r, "hours", def, most)
}

// apNode answers 404 for a node that is no AP the caller may view.
func apNode(c call, id hierarchy.NodeID) error {
	t := c.state.Org.Locations
	if n, ok := t.Node(id); !ok || n.Kind != hierarchy.KindAP || !may(c, change.Locations, t, id, access.View) {
		return errNotFound
	}
	return nil
}

// mayView is the APs the caller may view, below one Locations node where
// under names it.
func mayView(c call, under hierarchy.NodeID) []hierarchy.NodeID {
	t := c.state.Org.Locations
	var ids []hierarchy.NodeID
	for _, id := range t.APs() {
		if !may(c, change.Locations, t, id, access.View) {
			continue
		}
		if under != "" && under != id && !slices.Contains(t.Ancestry(id), under) {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

// namer names the nodes of a tree: each by its name, or by its ID where the
// tree has no such node.
func namer(t *hierarchy.Tree) func(hierarchy.NodeID) string {
	return func(id hierarchy.NodeID) string {
		if n, ok := t.Node(id); ok {
			return n.Name
		}
		return string(id)
	}
}

// clientMAC is the client a path names by its MAC, in lower case: a 400
// where it is not one.
func clientMAC(r *http.Request) (string, error) {
	mac := strings.ToLower(r.PathValue("mac"))
	if !macRE.MatchString(mac) {
		return "", badRequest("a client is named by its MAC, such as aa:bb:cc:00:11:22")
	}
	return mac, nil
}
