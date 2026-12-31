package api

import (
	"regexp"
)

// What an AP says of itself as a system, and its checks: the per-user keys
// it holds, its clock, and the libraries a process holds two builds of.

type keysState struct {
	Version string `json:"version"`
	Count   int    `json:"count"`
}

var keysVersionRE = regexp.MustCompile(`^[0-9a-f]{0,64}$`)

// check holds what an AP says of its keys to what the agent writes.
func (k *keysState) check() error {
	if k != nil && (!keysVersionRE.MatchString(k.Version) || k.Count < 0 || k.Count > 1<<20) {
		return badRequest("keys: version is hex, count 0 or more")
	}
	return nil
}

// timeState is whether the AP's clock is synchronized, as ntpd last said
// (0069): null until it has said; its stratum and offset in seconds; seconds
// since it said so; and the time servers ntpd was started with. Zone and
// Rule are its clock's zone (0262): UCI's name, and the POSIX rule in
// effect, null where the agent is older.
type timeState struct {
	Synced  *bool    `json:"synced"`
	Stratum *int     `json:"stratum"`
	Offset  *float64 `json:"offset"`
	Ago     *int64   `json:"ago"`
	Servers []string `json:"servers"`
	Zone    *string  `json:"zone"`
	Rule    *string  `json:"rule"`
	// Now is what its clock read as it made the report, in Unix seconds
	// (0483). An older agent leaves it out.
	Now *int64 `json:"now,omitempty"`
}

// check holds what an AP says of its clock to what the agent writes.
func (t *timeState) check() error {
	if t == nil {
		return nil
	}
	if (t.Stratum != nil && (*t.Stratum < 0 || *t.Stratum > 16)) || (t.Ago != nil && *t.Ago < 0) || len(t.Servers) > 8 {
		return badRequest("time: stratum is 0 to 16, ago cannot be negative, at most 8 servers")
	}
	if t.Now != nil && *t.Now < 0 {
		return badRequest("time: now is in Unix seconds, not negative")
	}
	for _, sv := range t.Servers {
		if err := plainText("time server", sv, 253); err != nil {
			return err
		}
	}
	if t.Zone != nil {
		if err := plainText("time zone", *t.Zone, 64); err != nil {
			return err
		}
	}
	if t.Rule != nil {
		if err := plainText("time rule", *t.Rule, 128); err != nil {
			return err
		}
	}
	return nil
}

// mixedLib is a library of which a process on the AP holds two builds at
// once (0317): its name as libubox.so, the builds by their sonames' suffixes,
// and the processes, by the script ucode runs or the program.
type mixedLib struct {
	Lib    string   `json:"lib"`
	Builds []string `json:"builds"`
	Procs  []string `json:"procs"`
}

// mixedLibsMost is the most libraries a report says.
const mixedLibsMost = 8

var (
	mixedLibRE   = regexp.MustCompile(`^lib[A-Za-z0-9_.+-]{1,60}\.so$`)
	mixedBuildRE = regexp.MustCompile(`^[0-9][0-9.]{0,23}$`)
)

// check holds one library's account to what the agent writes.
func (m mixedLib) check() error {
	bad := !mixedLibRE.MatchString(m.Lib) || len(m.Builds) < 2 || len(m.Builds) > 8 || len(m.Procs) < 1 || len(m.Procs) > 16
	for _, b := range m.Builds {
		bad = bad || !mixedBuildRE.MatchString(b)
	}
	for _, p := range m.Procs {
		bad = bad || !fwDeviceRE.MatchString(p)
	}
	if bad {
		return badRequest("mixed_libs: not a library as the agent writes it")
	}
	return nil
}
