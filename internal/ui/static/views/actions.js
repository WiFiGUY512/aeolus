// An AP's actions (0104): AP ID lighting (0491), Restart Wi-Fi and Reboot, asked of it
// once each, which it takes up on its next poll, within about a minute; and
// what came of the latest ones, a client's Reconnect among them (0107).

import { h } from '../dom.js';
import { get, post } from '../api.js';
import { ago, releaseName } from '../format.js';
import { flash } from '../refresh.js';

const KINDS = [
	['locate', 'AP ID lighting', 'Flash every LED on it, to find it on site', null],
	['locate-stop', 'AP ID lighting off', 'Its LEDs go back to what they did', null],
	['restart-wifi', 'Restart Wi-Fi', 'Restart its Wi-Fi: every client on it drops, and joins again in a few seconds.', 'Its clients drop for a few seconds.'],
	['reboot', 'Reboot', 'Reboot it: it is off the air, and its wired clients cut off, for about two minutes.', 'It is off the air for about two minutes.'],
];
const STATE = { pending: ['', 'waiting for the AP'], running: ['', 'taken up by the AP'], done: ['ok', 'done'], failed: ['bad', 'failed'], expired: ['warn', 'expired: the AP did not take it up'] };

// askIn asks in box whether the AP id, called name, is to do kind: label,
// what it costs (warn), and the buttons to do it or not.
function askIn(box, id, name, kind, label, warn) {
	box.replaceChildren(h('div', { class: 'preview', 'data-editing': true },
		h('div', null, h('strong', null, `${label} ${name}?`)),
		warn && h('div', { class: 'sub warn' }, warn),
		h('div', { class: 'sub' }, 'It does it on its next poll, within about a minute.'),
		h('div', { class: 'actions' },
			h('button', { type: 'button', class: `button ${kind === 'reboot' ? 'danger' : 'primary'}`, onclick: async (e) => {
				e.currentTarget.disabled = true;
				try {
					await post(`/v1/aps/${encodeURIComponent(id)}/actions`, { kind });
					box.replaceChildren();
					flash(`${label}: asked of ${name}; it acts on its next poll.`);
				} catch (err) {
					box.replaceChildren(h('div', { class: 'error' }, err.message));
				}
			} }, label),
			h('button', { type: 'button', class: 'button', onclick: () => box.replaceChildren() }, 'Cancel'))));
}

// hmm says minutes as hours and minutes, as 1:30.
const hmm = (m) => `${Math.floor(m / 60)}:${String(m % 60).padStart(2, '0')}`;

// identifyIn asks in box how long the AP id, called name, is to flash its
// LEDs (0491): hours and minutes, as someone may be hours away from it. It
// says until when it does already, as far as the AP's actions tell.
async function identifyIn(box, id, name) {
	const label = 'AP ID lighting';
	const url = `/v1/aps/${encodeURIComponent(id)}/actions`;
	const pick = (title, list, at) => h('select', { 'aria-label': title, title }, list.map((n) => h('option', { value: n, selected: n === at }, String(n).padStart(2, '0'))));
	const hours = pick('Hours', [...Array(25).keys()], 1);
	const minutes = pick('Minutes', [...Array(12).keys()].map((i) => i * 5), 0);
	const ask = async (e, body, said) => {
		e.currentTarget.disabled = true;
		try {
			await post(url, body);
			box.replaceChildren();
			flash(`${label} ${said}: asked of ${name}.`);
		} catch (err) {
			box.replaceChildren(h('div', { class: 'error' }, err.message));
		}
	};
	const on = h('button', { type: 'button', class: 'button primary', onclick: (e) => ask(e, { kind: 'locate', minutes: length() }, `on for ${hmm(length())}`) }, 'Turn on');
	const length = () => Number(hours.value) * 60 + Number(minutes.value);
	// A day at most, and not for no time at all.
	const check = () => { on.disabled = length() < 5 || length() > 1440; };
	hours.addEventListener('change', check);
	minutes.addEventListener('change', check);
	const until = h('div', { class: 'sub' });
	box.replaceChildren(h('div', { class: 'preview', 'data-editing': true },
		h('div', null, h('strong', null, `${label}: ${name}`)),
		h('div', { class: 'sub' }, 'Flashes every LED on the AP, also where its LEDs are off. Ends by itself, or when the AP restarts.'),
		until,
		h('div', { class: 'actions' }, h('span', { class: 'sub' }, 'Time, hh:mm'), hours, ':', minutes),
		h('div', { class: 'actions' }, on,
			h('button', { type: 'button', class: 'button', onclick: (e) => ask(e, { kind: 'locate-stop' }, 'off') }, 'Turn off'),
			h('button', { type: 'button', class: 'button', onclick: () => box.replaceChildren() }, 'Cancel'))));
	try {
		const last = ((await get(url)).actions || []).find((a) => a.kind.startsWith('locate') && a.state !== 'failed' && a.state !== 'expired');
		const end = last?.kind === 'locate' && new Date(last.at).getTime() + (last.params?.minutes ?? 0) * 60000;
		if (end > Date.now()) until.textContent = `On until ${new Date(end).toLocaleString([], { weekday: 'short', hour: 'numeric', minute: '2-digit' })}, set by ${last.actor}.`;
	} catch { /* asked all the same */ }
}

// rebootButton asks an AP to reboot from its page's heading, beside Rename
// and Move, on every tab (Griff, 2026-10-15: "need an AP reboot button
// here"): asked first, as from its Actions.
export function rebootButton(id, name, box, cls = 'rename head') {
	const [kind, label, title, warn] = KINDS.find(([k]) => k === 'reboot');
	return h('button', { type: 'button', class: `button small ${cls}`, title, onclick: () => askIn(box, id, name, kind, label, warn) }, `${label}…`);
}

// terminalButton opens a terminal on the AP (0198), a shell there as root,
// in a window of its own, one an AP: an admin's, beside Reboot.
export function terminalButton(id, name, cls = 'rename head') {
	const url = `/ui/terminal.html#ap=${encodeURIComponent(id)}&name=${encodeURIComponent(name)}`;
	return h('button', { type: 'button', class: `button small ${cls}`, title: 'A shell on this AP as root, in a window of its own',
		onclick: () => window.open(url, `aeolus-terminal-${id}`, 'width=920,height=580') }, 'Terminal ↗');
}

// actionButtons are AP ID lighting and Restart Wi-Fi, for the AP's heading beside
// Reboot… (0284): one that costs its clients something is asked first.
export function actionButtons(id, name, box, cls = 'rename head') {
	return KINDS.filter(([k]) => k !== 'reboot' && k !== 'locate-stop').map(([kind, label, title, warn]) => h('button', {
		type: 'button', class: `button small ${cls}`, title,
		onclick: () => (kind === 'locate' ? identifyIn(box, id, name) : warn ? askIn(box, id, name, kind, label, warn) : post(`/v1/aps/${encodeURIComponent(id)}/actions`, { kind })
			.then(() => flash(`${label}: asked of ${name}; it acts on its next poll.`)).catch((err) => box.replaceChildren(h('div', { class: 'error' }, err.message)))),
	}, warn || kind === 'locate' ? `${label}…` : label));
}

// actionsPanel is what came of the latest actions asked of the AP, its
// client tests apart; nothing where none was asked. They are asked from its
// heading (0284).
export async function actionsPanel(id) {
	let list = [];
	try {
		list = (await get(`/v1/aps/${encodeURIComponent(id)}/actions`)).actions || [];
	} catch { /* an older manager has none */ }
	// Its client tests are under Assurance, each with what it found: here,
	// the others, the latest few, a line each.
	const others = list.filter((a) => a.kind !== 'client-test').slice(0, 4);
	if (!others.length) return null;
	return h('section', { class: 'panel' },
		h('h2', { title: 'What it was asked to do lately. It does it on its next poll, within about a minute.' }, 'Asked of it lately'),
		// What came of one is said where it did not go well; of one that did, on hover.
		h('table', { class: 'list wraps' },
			others.map((a) => h('tr', { title: a.result || null },
				h('td', null, a.kind === 'disconnect' ? ['Reconnect ', h('span', { class: 'mono' }, a.target)]
					// One of its own networks, not Aeolus's, taken out (0137).
					: a.kind === 'remove-network' ? `Take out its own network ${a.params?.ssid ? `“${a.params.ssid}”` : 'with no name'}`
						// A flash with an image the manager keeps (0361).
						: a.kind === 'firmware' ? `Flash ${releaseName(a.params?.release || '')}`
						: a.kind === 'best-connection' ? 'Go back to its first internet connection'
						: a.kind === 'locate' && a.params?.minutes ? `AP ID lighting, ${hmm(a.params.minutes)}`
						: KINDS.find(([k]) => k === a.kind)?.[1] ?? a.kind),
				h('td', { class: 'sub' }, `${ago(a.at)} · ${a.actor}`),
				h('td', null, h('span', { class: `chip ${STATE[a.state]?.[0] ?? ''}` }, STATE[a.state]?.[1] ?? a.state),
					a.result && a.state !== 'done' && h('span', { class: 'sub' }, ` ${a.result}`))))));
}
