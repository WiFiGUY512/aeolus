package alerts

// The parts of an AP's state report that alerts read, and what is read out
// of them: its Thread and Zigbee radio's daemons, the networks it hears,
// and the switch its uplink is plugged in to.

// report is the parts of a state report alerts read (0040, 0059, 0061,
// 0064, 0065, 0069, 0079).
type report struct {
	WirelessMissing bool `json:"wireless_missing"`
	// How long it has been up, in seconds, when it made the report.
	Uptime *int64 `json:"uptime"`
	// Each radio's networks on the air, of those it has, and for how long
	// fewer (0216).
	Radios []struct {
		Radio    string   `json:"radio"`
		Band     string   `json:"band"`
		BSS      *int     `json:"bss"`
		BSSWant  *int     `json:"bss_want"`
		ShortFor *int     `json:"short_for"`
		Missing  []string `json:"missing"`
	} `json:"radios"`
	// Its Ethernet ports (0053, 0093): their link, speed and duplex as
	// "1000F", and the fastest each end offers, in Mbit/s.
	Ports []struct {
		Name       string `json:"name"`
		Up         bool   `json:"up"`
		Speed      string `json:"speed"`
		Max        *int   `json:"max"`
		PartnerMax *int   `json:"partner_max"`
	} `json:"ports"`
	Agent *struct {
		Hash   string `json:"hash"`
		Update *struct {
			Version string `json:"version"`
			Hash    string `json:"hash"`
			State   string `json:"state"`
			Why     string `json:"why"`
			Ago     *int   `json:"ago"`
		} `json:"update"`
	} `json:"agent"`
	Transports map[string]struct {
		Active       string `json:"active"`
		CannotSwitch string `json:"cannot_switch"`
	} `json:"transports"`
	// What holds the clients of its networks that reach the internet alone
	// (0370).
	Reach *struct {
		Interfaces int  `json:"interfaces"`
		Loaded     bool `json:"loaded"`
	} `json:"reach"`
	// What holds its networks' limits and classes (0373).
	Traffic *struct {
		Interfaces int  `json:"interfaces"`
		Loaded     bool `json:"loaded"`
	} `json:"traffic"`
	// Its networks' portals (0371).
	Portal *struct {
		Networks int  `json:"networks"`
		Loaded   bool `json:"loaded"`
		Serving  bool `json:"serving"`
	} `json:"portal"`
	// Its addresses on networks its own Wi-Fi serves (0209).
	OnAir []struct {
		Interface  string   `json:"interface"`
		Management bool     `json:"management"`
		VLAN       *int     `json:"vlan"`
		SSIDs      []string `json:"ssids"`
	} `json:"on_air"`
	OffAir map[string]struct {
		Off bool   `json:"off"`
		Ago *int   `json:"ago"`
		Why string `json:"why"`
	} `json:"off_air"`
	// Its radios whose firmware crashed (0310).
	FWCrashes []struct {
		Ago       *int     `json:"ago"`
		Driver    string   `json:"driver"`
		Device    string   `json:"device"`
		Why       *string  `json:"why"`
		Recovered bool     `json:"recovered"`
		Lost      bool     `json:"lost"`
		Radios    []string `json:"radios"`
		Bands     []string `json:"bands"`
		Scan      bool     `json:"scan"`
	} `json:"fw_crashes"`
	// The libraries a process holds two builds of at once (0317).
	MixedLibs []struct {
		Lib    string   `json:"lib"`
		Builds []string `json:"builds"`
		Procs  []string `json:"procs"`
	} `json:"mixed_libs"`
	VXLAN *struct {
		Tunnels []struct {
			VNI     int    `json:"vni"`
			Peer    string `json:"peer"`
			Standby bool   `json:"standby"`
			Gone    bool   `json:"gone"`
			Probe   *struct {
				Verdict string `json:"verdict"`
			} `json:"probe"`
		} `json:"tunnels"`
		Loops []struct {
			Port string `json:"port"`
			VNI  int    `json:"vni"`
			Ago  *int   `json:"ago"`
		} `json:"loops"`
	} `json:"vxlan"`
	UplinkVLANs []struct {
		VLAN    int    `json:"vlan"`
		Verdict string `json:"verdict"`
	} `json:"uplink_vlans"`
	UplinkNeighbor *lldpNeighbor `json:"uplink_neighbor"`
	// Its internet connections, in the order they are used (0470).
	Gateway *struct {
		Running     bool   `json:"running"`
		Online      bool   `json:"online"`
		Active      string `json:"active"`
		Since       *int   `json:"since"`
		Connections []struct {
			ID      string `json:"id"`
			Port    string `json:"port"`
			State   string `json:"state"`
			Ago     *int   `json:"ago"`
			Address string `json:"address"`
		} `json:"connections"`
	} `json:"gateway"`
	DHCP map[string]struct {
		Answered   int `json:"answered"`
		Unanswered int `json:"unanswered"`
		// Whose requests went unanswered, by MAC, at most 16.
		UnansweredClients []string    `json:"unanswered_clients"`
		Servers           []dhcpHeard `json:"servers"`
	} `json:"dhcp"`
	Radius []struct {
		Network string `json:"network"`
		Server  string `json:"server"`
		Port    int    `json:"port"`
		Verdict string `json:"verdict"`
		Second  bool   `json:"second"`
	} `json:"radius"`
	// Its Thread and Zigbee radio (0379): whether it is on, which of its
	// sides are, and the daemons that serve it.
	IoTRadio *struct {
		Enabled  bool                 `json:"enabled"`
		Services map[string]iotDaemon `json:"services"`
		// How often the radio has reset since its service started, and
		// when last, by the AP's clock (0391).
		// And who reset it last, radio or daemon, with the reason the
		// radio gave where it was the radio (0394).
		Radio *struct {
			Resets              int    `json:"resets"`
			LastReset           int64  `json:"last_reset"`
			LastResetBy         string `json:"last_reset_by"`
			LastResetReason     *int   `json:"last_reset_reason"`
			LastResetReasonName string `json:"last_reset_reason_name"`
		} `json:"radio"`
		Thread *struct {
			Enabled bool `json:"enabled"`
		} `json:"thread"`
		Zigbee *struct {
			Enabled bool `json:"enabled"`
		} `json:"zigbee"`
	} `json:"iot_radio"`
	ScanRadio *struct {
		State      string `json:"state"`
		Networks   *int   `json:"networks"`
		LookedAgo  *int64 `json:"looked_ago"`
		Heals      *int   `json:"heals"`
		HealFailed *int   `json:"heal_failed"`
	} `json:"scan_radio"`
	Health *struct {
		CPU *int `json:"cpu"`
		// The busiest of its cores since its last report (0405).
		CoreMax *struct {
			Core    int `json:"core"`
			Busy    int `json:"busy"`
			Softirq int `json:"softirq"`
		} `json:"core_max"`
		MemTotal     int64    `json:"mem_total"`
		MemAvailable int64    `json:"mem_available"`
		StorageTotal int64    `json:"storage_total"`
		StorageFree  int64    `json:"storage_free"`
		Temp         *float64 `json:"temp"`
	} `json:"health"`
	Time *struct {
		Synced *bool   `json:"synced"`
		Rule   *string `json:"rule"` // the clock's zone, as a POSIX rule (0262)
	} `json:"time"`
	RRM *struct {
		// The channels it rated, by band, and whether each is its best
		// (0073): where its radio would move (0267).
		Ratings []struct {
			Band  string `json:"band"`
			Best  bool   `json:"best"`
			Stale bool   `json:"stale"`
		} `json:"ratings"`
		Others []struct {
			BSSID   string  `json:"bssid"`
			SSID    string  `json:"ssid"`
			Band    string  `json:"band"`
			Channel int     `json:"channel"`
			Signal  float64 `json:"signal"`
			Ago     *int    `json:"ago"`
		} `json:"others"`
		// Power control's radios, with what it says of their clients
		// (0206).
		APC []struct {
			Band        string `json:"band"`
			Power       int    `json:"power"`
			Clients     string `json:"clients"`
			ClientFloor *int   `json:"client_floor"`
			Lonely      []struct {
				MAC      string `json:"mac"`
				Est      int    `json:"est"`
				Measured bool   `json:"measured"`
			} `json:"lonely"`
			Distress *struct {
				At       int64      `json:"at"`
				Why      string     `json:"why"`
				Scanning int        `json:"scanning"`
				Left     int        `json:"left"`
				Ratio    []*float64 `json:"ratio"`
				Acted    bool       `json:"acted"`
			} `json:"distress"`
		} `json:"apc"`
		// The radios that can't scan (0120, 0263): band, channel, why
		// (dfs or refused), seconds since, and where a radio that looks
		// before it uses a DFS channel steps off to.
		CannotScan []struct {
			Band    string `json:"band"`
			Channel int    `json:"channel"`
			Why     string `json:"why"`
			Ago     int    `json:"ago"`
			Home    int    `json:"home"`
		} `json:"cannot_scan"`
	} `json:"rrm"`
	Airscan *struct {
		BSS []struct {
			BSSID   string  `json:"bssid"`
			SSID    string  `json:"ssid"`
			Band    string  `json:"band"`
			Channel int     `json:"channel"`
			Signal  float64 `json:"signal"`
			Wired   *bool   `json:"wired"`
			VLANs   []int   `json:"vlans"`
			Ago     *int    `json:"ago"`
		} `json:"bss"`
	} `json:"airscan"`
}

// iotDaemon is a daemon of an AP's Thread and Zigbee radio as its report
// has it (0379): up, or started and waiting for what it needs, or neither;
// and, of those that say, its link to the chip and whether it answers.
type iotDaemon struct {
	Up        bool  `json:"up"`
	Waiting   bool  `json:"waiting"`
	Link      *bool `json:"link"`
	Answering *bool `json:"answering"`
}

// how says what is wrong with a daemon, or "" where nothing is: it does
// not run, or runs and is of no use.
func (d iotDaemon) how() string {
	switch {
	case !d.Up && d.Waiting:
		return "has started and still waits for what it needs"
	case !d.Up:
		return "is not running"
	case d.Link != nil && !*d.Link:
		return "runs, and its link to the chip is down"
	case d.Answering != nil && !*d.Answering:
		return "runs, and does not answer"
	}
	return ""
}

// iotDaemons are the daemons of an AP's Thread and Zigbee radio an alert is
// raised for (0384), in the order they rest on each other: its name in the
// report, the side of the radio it serves ("" for the one both rest on),
// the alert's short word and what its being down takes away. The Bluetooth
// bridge is not among them: what uses it says so itself (0156).
var iotDaemons = []struct{ name, side, short, lost string }{
	{"cpcd", "", "Thread and Zigbee chip not reached", "the daemon that speaks to its Thread and Zigbee chip %s: neither Thread nor Zigbee works on this AP, nor the chip's Bluetooth"},
	{"otbr", "thread", "Thread border router down", "its Thread border router %s: Thread devices have no way to the network through this AP"},
	{"zigbeed", "zigbee", "Zigbee coordinator down", "the daemon of its Zigbee coordinator %s: a home hub that has this AP for its Zigbee radio cannot reach its Zigbee devices"},
}

// heardNet is a network an AP hears, by its RRM's scans or its scan radio's
// (0105, 0160), and whether the scan radio found it on the wire, and on
// which VLANs.
type heardNet struct {
	BSSID, SSID, Band string
	Channel           int
	Signal            float64
	Ago               *int
	Wired             bool
	VLANs             []int
}

// heard is the networks the report says its AP hears, once each by BSSID:
// RRM's first, then those only the scan radio heard.
func (r report) heard() []heardNet {
	var out []heardNet
	at := map[string]int{}
	if r.RRM != nil {
		for _, o := range r.RRM.Others {
			at[o.BSSID] = len(out)
			out = append(out, heardNet{BSSID: o.BSSID, SSID: o.SSID, Band: o.Band, Channel: o.Channel, Signal: o.Signal, Ago: o.Ago})
		}
	}
	if r.Airscan != nil {
		for _, b := range r.Airscan.BSS {
			wired := b.Wired != nil && *b.Wired
			if i, ok := at[b.BSSID]; ok {
				if wired {
					out[i].Wired, out[i].VLANs = true, b.VLANs
				}
				continue
			}
			at[b.BSSID] = len(out)
			out = append(out, heardNet{BSSID: b.BSSID, SSID: b.SSID, Band: b.Band, Channel: b.Channel, Signal: b.Signal, Ago: b.Ago, Wired: wired, VLANs: b.VLANs})
		}
	}
	return out
}

// lldpNeighbor is what the switch the AP's uplink is plugged into says of
// itself and of its port, by LLDP (0064).
type lldpNeighbor struct {
	System          string `json:"system"`
	Chassis         string `json:"chassis"`
	Port            string `json:"port"`
	PortKind        string `json:"port_kind"`
	PortDescription string `json:"port_description"`
	VLANs           []int  `json:"vlans"`
}
