package alerts

// The kinds of alert there are, and the group each is of (0369): what a
// site goes by to say which it wants sent, and where. A kind more is a row
// here; a test holds every alert the package raises to the table.

// The groups of alerts, in the order they are listed: a site may send each
// somewhere of its own, or nowhere.
const (
	GroupAP       = "ap"       // the AP itself: reached or not, its config, its agent, its firmware, its health
	GroupRadio    = "radio"    // its radios: on the air or not, their channels, their power
	GroupClients  = "clients"  // its clients: getting on, staying on, struggling
	GroupNetwork  = "network"  // the wire and what is beyond it: uplink, tunnels, VLANs, DHCP, RADIUS, switches
	GroupSecurity = "security" // what does not belong: rogues, and clients on them
	GroupManager  = "manager"  // the manager itself: its backups, its certificate
)

// Groups are the groups, in order.
var Groups = []string{GroupAP, GroupRadio, GroupClients, GroupNetwork, GroupSecurity, GroupManager}

// KindInfo is one kind of alert: its name, its group, and what it is in a
// few words.
type KindInfo struct {
	Kind  string `json:"kind"`
	Group string `json:"group"`
	What  string `json:"what"`
}

// AlertKinds is every kind of alert, a group at a time.
var AlertKinds = []KindInfo{
	{"offline", GroupAP, "the AP has not called"},
	{"never-seen", GroupAP, "the AP has never called"},
	{"again", GroupAP, "the AP enrolled again, and waits to be let back in"},
	{"unassigned", GroupAP, "an AP waits in Landing Zone"},
	{"held", GroupAP, "its config breaks a rule, and is held"},
	{"refused", GroupAP, "its render check refused a config"},
	{"apply-failed", GroupAP, "a config did not apply"},
	{"behind", GroupAP, "it has not taken up its version"},
	{"agent-update", GroupAP, "an agent update failed or was rolled back"},
	{"firmware-refused", GroupAP, "its own checks refused a firmware image"},
	{"firmware-failed", GroupAP, "its flash did not take, or it is not back"},
	{"firmware-no-image", GroupAP, "no firmware image for its board"},
	{"reports-stopped", GroupAP, "its state reports stopped"},
	{"reports-refused", GroupAP, "the manager refused its state reports"},
	{"report-trimmed", GroupAP, "part of its state report could not be read"},
	{"minutes-stopped", GroupAP, "its radios' minutes stopped"},
	{"mixed-libs", GroupAP, "a process holds two builds of a library"},
	{"clock", GroupAP, "its clock is not synced"},
	{"clock-zone", GroupAP, "its clock is in another zone than its settings say"},
	{"cpu-busy", GroupAP, "its processor is busy"},
	{"core-pinned", GroupAP, "one of its cores is pinned"},
	{"memory-low", GroupAP, "its memory is low"},
	{"storage-low", GroupAP, "its storage is low"},
	{"hot", GroupAP, "it runs hot"},
	{"iot-radio-down", GroupAP, "a daemon of its Thread and Zigbee radio does not run"},
	{"iot-radio-reset", GroupAP, "its Thread and Zigbee radio reset itself"},

	{"radio-down", GroupRadio, "a radio has none of its networks on the air"},
	{"radio-short", GroupRadio, "a radio has some of its networks off the air"},
	{"no-country", GroupRadio, "no country is set for its radios"},
	{"radio-no-power", GroupRadio, "a radio serves at no power"},
	{"wireless-missing", GroupRadio, "netifd lost its wireless object"},
	{"fw-crash", GroupRadio, "a radio's firmware crashed"},
	{"beacons", GroupRadio, "a radio's beacons fail"},
	{"slow-radio", GroupRadio, "a radio runs slowly in client tests"},
	{"scan-radio", GroupRadio, "its scan radio hears nothing"},
	{"cannot-scan", GroupRadio, "a channel cannot be looked at"},
	{"cannot-switch", GroupRadio, "a radio could not move channel"},
	{"rrm-nowhere", GroupRadio, "no channel is rated for a radio"},
	{"channel-shared", GroupRadio, "two of your APs share a channel, and nothing moves them apart"},
	{"apc-client", GroupRadio, "power control holds back for a client"},
	{"apc-distress", GroupRadio, "power control cannot reach its target"},

	{"joins-failing", GroupClients, "clients cannot get on a network"},
	{"rejoins", GroupClients, "a client comes online again and again"},
	{"stuck", GroupClients, "a client asks for its network and never joins"},
	{"struggling", GroupClients, "a named client struggles"},
	{"pin-moved", GroupClients, "a pinned client seems to have moved"},
	{"client-test", GroupClients, "a network fails its client tests"},
	{"ble-silent", GroupClients, "a named Bluetooth device is not heard"},

	{"no-transport", GroupNetwork, "a network has no transport"},
	{"tunnel-gone", GroupNetwork, "a tunnel's device is gone"},
	{"tunnel-down", GroupNetwork, "a tunnel is down"},
	{"on-fallback", GroupNetwork, "a network is on its fallback"},
	{"off-air", GroupNetwork, "a network is off the air while its way on is down"},
	{"no-internet", GroupNetwork, "the internet gateway reaches the internet by no connection"},
	{"on-backup", GroupNetwork, "the internet is by a backup connection"},
	{"connection-down", GroupNetwork, "an internet connection that is not in use does not work"},
	{"gateway-unwatched", GroupNetwork, "nothing looks after the gateway's internet connections"},
	{"vlan-silent", GroupNetwork, "a VLAN is silent on the uplink"},
	{"dhcp-silent", GroupNetwork, "DHCP does not answer"},
	{"dhcp-servers", GroupNetwork, "another DHCP server answers"},
	{"radius-silent", GroupNetwork, "a RADIUS server does not answer"},
	{"radius-on-second", GroupNetwork, "a network signs in against its second RADIUS server"},
	{"radius-second-silent", GroupNetwork, "a network's second RADIUS server does not answer"},
	{"loop", GroupNetwork, "a loop on the wire"},
	{"link-slow", GroupNetwork, "its uplink runs under what both ends can"},
	{"link-half", GroupNetwork, "its uplink is half duplex"},
	{"uplink-errors", GroupNetwork, "errors on its uplink"},
	{"uplink-flaps", GroupNetwork, "its uplink goes up and down"},
	{"uplink-full", GroupNetwork, "its uplink is full"},
	{"shared-with-wifi", GroupNetwork, "it is managed on a network its own Wi-Fi serves"},
	{"switch-unread", GroupNetwork, "a switch cannot be read"},
	{"switch-port-errors", GroupNetwork, "errors on a switch port that matters"},
	{"switch-port-drops", GroupNetwork, "drops on a switch port that matters"},
	{"switch-port-flaps", GroupNetwork, "a switch port that matters goes up and down"},
	{"switch-port-full", GroupNetwork, "a switch port that matters is full"},

	{"reach-open", GroupSecurity, "the firewall that holds a network's clients is not loaded"},
	{"traffic-open", GroupNetwork, "the firewall that holds a network's rate limits is not loaded"},
	{"portal-open", GroupSecurity, "the rules that send a network's clients to its portal are not loaded"},
	{"portal-down", GroupClients, "a network's portal does not answer"},
	{"rogue-wired", GroupSecurity, "a rogue AP on the wire"},
	{"rogue", GroupSecurity, "a network that claims to be one of the site's"},
	{"client-on-rogue", GroupSecurity, "a client of the site's on a rogue"},
	{"passphrase-guessing", GroupSecurity, "a network's passphrase is guessed at"},
	{"join-flood", GroupSecurity, "a flood of devices that begin to join and never finish"},

	{"backup-failed", GroupManager, "the manager's backup of itself was not made"},
	{"certificate-ends", GroupManager, "the manager's certificate ends soon, and the next one is not served"},
}

var kindGroups = func() map[string]string {
	out := make(map[string]string, len(AlertKinds))
	for _, k := range AlertKinds {
		out[k.Kind] = k.Group
	}
	return out
}()

// GroupOf is the group a kind of alert is of; "" for one the table does
// not have.
func GroupOf(kind string) string { return kindGroups[kind] }

// KnownKind says whether a kind of alert is one there is.
func KnownKind(kind string) bool { _, ok := kindGroups[kind]; return ok }
