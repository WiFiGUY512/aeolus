// Sign-in on the AP's own Ethernet ports (0383): what hostapd is told for a
// port, and what the daemon does with what it sees. No I/O here: aeolus-wired
// reads the settings, looks at the ports, asks hostapd and netifd, and
// writes what this decides.
//
// A port with sign-in is in the uplink's bridge with netifd's `auth` on its
// device: netifd withholds its VLANs until it is told the port is
// authorized. hostapd runs 802.1X on the port itself, by its wired driver,
// as one more interface of the hostapd that serves the Wi-Fi, and enforces
// nothing: this daemon tells netifd when a device has signed in. netifd
// takes the authorization back when the port's link goes.

'use strict';

// WAYS are the ways a device signs in on a port, as a setting names them
// (ports.<name>.sign_in) and as the renderer writes them. One, so far.
const WAYS = { '802.1x': '8021x' };

// PORT is a port's name, as a setting can name one.
const PORT = /^[a-z][a-z0-9._-]{0,15}$/;

// MOST is how many ports with sign-in an AP runs at the most.
const MOST = 16;

// hostapd lets go of a wired station it has not heard for this long, in
// seconds, whatever it sends: a day, so that who signed in can be said.
// The port stays open until its link goes, however that is.
const INACTIVE = 86400;

// plain says a string is printable ASCII alone, so that nothing in it
// starts a line of hostapd's config. Each byte is looked at: a regular
// expression's ^ and $ are the whole string's on one build of ucode and a
// line's on another, where "a\nb" passes /^[ -~]*$/ (OpenWrt 25.12 against
// the main of 2026-11, seen on two APs).
function plain(v) {
	if (type(v) != 'string')
		return false;
	for (let i = 0; i < length(v); i++) {
		let c = ord(v, i);
		if (c < 32 || c > 126)
			return false;
	}
	return true;
}

// way_of is a way of sign-in as the daemon's section writes it, or null.
function way_of(setting) {
	return WAYS[setting ?? ''] ?? null;
}

// port_of reads one port's entry of the daemon's section, as the renderer
// writes it: its name, then its way ("lan2 8021x"). Null where it is none.
function port_of(entry) {
	let w = plain(entry) ? split(trim(entry), /[ \t]+/) : [];
	if (length(w) != 2 || !match(w[0], PORT) || index(values(WAYS), w[1]) < 0)
		return null;
	return { port: w[0], way: w[1] };
}

// settings_of is the daemon's section as it is used: the ports, by name,
// once each and MOST at the most, and the RADIUS server they sign in
// against. radius is null where no server is said, or what is said of it is
// not fit to write to hostapd.
function settings_of(s) {
	let ports = {}, list = type(s?.port) == 'array' ? s.port : (s?.port != null ? [s.port] : []);
	for (let e in list) {
		let p = port_of(e);
		if (p && !ports[p.port] && length(ports) < MOST)
			ports[p.port] = p.way;
	}
	let port = +(s?.auth_port ?? 1812);
	let fit = (v, most) => plain(v) && length(v) > 0 && length(v) <= most;
	let radius = fit(s?.auth_server, 253) && index(s.auth_server, ' ') < 0 && fit(s?.auth_secret, 128) && port >= 1 && port <= 65535
		? { server: s.auth_server, port: port, secret: s.auth_secret } : null;
	if (radius && fit(s?.nas_id, 48))
		radius.nas_id = s.nas_id;
	return { ports, radius };
}

// conf is hostapd's config for a port with 802.1X: its wired driver on the
// port, the server asked, and no second sign-in while the device stays.
// address is the server's, where its name was looked up.
function conf(port, radius, address) {
	let lines = [
		'driver=wired', `interface=${port}`, 'ctrl_interface=/var/run/hostapd',
		'ieee8021x=1', 'eap_reauth_period=0', `ap_max_inactivity=${INACTIVE}`,
		`auth_server_addr=${address ?? radius.server}`, `auth_server_port=${radius.port}`, `auth_server_shared_secret=${radius.secret}`,
		'dynamic_own_ip_addr=1',
	];
	if (radius.nas_id)
		push(lines, `nas_identifier=${radius.nas_id}`);
	return join('\n', lines) + '\n';
}

// fresh is the daemon's memory: of each port, the config hostapd was given,
// and who signed in on it and when.
function fresh() {
	return { ports: {} };
}

// look is one look at the ports with sign-in, and what is to be done.
//
//   want  the settings (settings_of);
//   seen  each port as it is now, by name: link, whether its cable has
//         one; there, whether hostapd has the port; clients, those hostapd
//         lists on it, by MAC, each { authorized }, or null where it did
//         not say; text, the config hostapd is to have for it (conf), or
//         null where none can be made; file, the config in its file, as
//         hostapd was last given it; open, whether netifd has the port
//         authorized;
//   now   the daemon's clock, in seconds.
//
// What is to be done, in order, each { do, port }:
//   write   the port's config, text, to its file;
//   remove  hostapd lets go of the port;
//   add     hostapd takes the port, by its file;
//   forget  hostapd forgets who signed in on it: its link went;
//   open    netifd is told the port is authorized.
//
// A port is opened when a device has signed in on it, and is told open at
// each look while that holds: netifd makes nothing of being told twice, and
// one that started again has forgotten. It holds until the port's link
// goes, which netifd closes it for by itself; hostapd is then told to
// forget, so that the next device signs in for itself. One device a port:
// netifd opens the port, not the device, so whatever is behind it is let
// through with the one that signed in.
//
// A device that signed in stays in through a change of the server, and
// through this daemon starting again: a port hostapd already has, by the
// config in its file, is left as it is, and one netifd has open is one a
// device signed in on, though hostapd no longer says which.
function look(st, want, seen, now) {
	let acts = [];
	for (let port in sort(keys(st.ports)))
		if (!want.ports[port]) {
			if (seen[port]?.there)
				push(acts, { do: 'remove', port });
			delete st.ports[port];
		}
	for (let port in sort(keys(want.ports))) {
		let p = st.ports[port] ??= { text: null, in: null, why: null }, s = seen[port] ?? {};
		p.link = !!s.link;
		// No server, or none that can be written: hostapd has nothing to
		// run, and the port stays shut.
		if (!s.link)
			p.in = null;
		else if (s.open && !p.in)
			p.in = { mac: null, at: now };
		if (s.text == null) {
			if (s.there)
				push(acts, { do: 'remove', port });
			p.text = null;
			p.running = false;
			p.why = 'no RADIUS server is set for the ports (wired.radius)';
			continue;
		}
		// As the daemon starts: hostapd has the port already, by the very
		// config it is to have.
		if (p.text == null && s.there && s.file == s.text)
			p.text = s.text;
		if (!s.there || p.text != s.text) {
			if (s.there)
				push(acts, { do: 'remove', port });
			push(acts, { do: 'write', port, text: s.text }, { do: 'add', port });
			p.text = s.text;
			p.running = false;
			p.why = null;
			if (p.in)
				push(acts, { do: 'open', port });
			continue;
		}
		p.running = true;
		p.why = null;
		if (!s.link) {
			if (p.in || p.was_link)
				push(acts, { do: 'forget', port });
			p.in = null;
			p.was_link = false;
			continue;
		}
		p.was_link = true;
		// Who it is, where hostapd says: also of one netifd had open.
		if (!p.in?.mac)
			for (let mac in sort(keys(s.clients ?? {})))
				if (s.clients[mac]?.authorized === true && match(mac, /^[0-9a-f]{2}(:[0-9a-f]{2}){5}$/)) {
					p.in = { mac, at: p.in?.at ?? now };
					break;
				}
		if (p.in)
			push(acts, { do: 'open', port });
	}
	return acts;
}

// failed says hostapd did not take a port: it is tried again at the next
// look, and said why meanwhile.
function failed(st, port, why) {
	let p = st.ports[port];
	if (!p)
		return;
	p.text = null;
	p.running = false;
	p.why = why;
}

// state is what the agent reports of each port with sign-in: its way,
// whether hostapd runs on it, and who signed in, how long ago; or why not.
function state(st, want, now) {
	let out = [];
	for (let port in sort(keys(want.ports))) {
		let p = st.ports[port] ?? {}, e = { port, way: want.ports[port], running: !!p.running, signed_in: p.in != null };
		if (p.in) {
			if (p.in.mac)
				e.mac = p.in.mac;
			e.ago = max(0, int(now - p.in.at));
		}
		if (p.why)
			e.why = substr(p.why, 0, 120);
		push(out, e);
	}
	return out;
}

export { WAYS, MOST, plain, way_of, port_of, settings_of, conf, fresh, look, failed, state };
