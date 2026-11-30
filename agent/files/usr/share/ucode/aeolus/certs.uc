// The manager's certificates an AP holds (0375). An AP knows its manager by
// a certificate it pins, and the certificate ends. So the manager says, on
// every answer to the AP's poll, which ones the AP is to hold: the one it
// serves, the next one where it has made it, and the one before while that
// has not ended. The AP fetches one it lacks over the line the one it
// holds keeps, checks it is the one named, and keeps them together in the
// file its TLS trusts. This is what reads the manager's word and the file,
// and says what the file is to be; the agent does the fetching and writing.

'use strict';

import { sha256 } from 'digest';

const BEGIN = '-----BEGIN CERTIFICATE-----', END = '-----END CERTIFICATE-----';

// blocks is the certificates in a PEM text, each as a PEM of its own.
// What is around and between them is left out.
function blocks(text) {
	let out = [], cur = null;
	for (let line in split(text ?? '', '\n')) {
		line = trim(line);
		if (line == BEGIN)
			cur = [];
		else if (line == END) {
			if (cur != null && length(cur))
				push(out, BEGIN + '\n' + join('\n', cur) + '\n' + END + '\n');
			cur = null;
		}
		else if (cur != null && length(line))
			push(cur, line);
	}
	return out;
}

// sum is what a certificate is known by: the SHA-256 of its DER, in hex.
// Null where the PEM is not one certificate.
function sum(pem) {
	let b = blocks(pem);
	if (length(b) != 1)
		return null;
	let lines = split(b[0], '\n');
	let der = b64dec(join('', slice(lines, 1, length(lines) - 2)));
	if (type(der) != 'string' || length(der) < 64)
		return null;
	return sha256(der);
}

// held is what a file of certificates holds: sums, in the file's order,
// each once, and pems, each certificate by its sum.
function held(text) {
	let sums = [], pems = {};
	for (let pem in blocks(text)) {
		let s = sum(pem);
		if (s && !pems[s]) {
			pems[s] = pem;
			push(sums, s);
		}
	}
	return { sums: sums, pems: pems };
}

// said reads the manager's word, its Aeolus-Certs header: cur:<sum>, and
// next:<sum> and prev:<sum> where there are such, with commas between. Null
// where there is none, or it is not wholly that: nothing is then touched.
function said(header) {
	if (type(header) != 'string' || !length(header))
		return null;
	let out = {};
	for (let part in split(header, ',')) {
		let m = match(trim(part), /^(cur|next|prev):([0-9a-f]{64})$/);
		if (!m || out[m[1]])
			return null;
		out[m[1]] = m[2];
	}
	return out.cur ? out : null;
}

// wanted is the certificates the manager's word names: the one it serves
// first.
function wanted(word) {
	return filter([word?.cur, word?.next, word?.prev], s => s != null);
}

// lacking is those the word names that pems has not, to be fetched. None
// where pems has not the one the manager serves: the AP reached the
// manager by a certificate it holds, so a word that says otherwise is not
// to be gone by, and the one it names least of all fetched on its say.
function lacking(pems, word) {
	if (!word?.cur || !pems[word.cur])
		return [];
	return filter(wanted(word), s => !pems[s]);
}

// bundle is what the file is to hold: of the certificates pems has, those
// the word names, the one the manager serves first. Null where pems lacks
// the one it serves: an AP that does not hold that one did not reach this
// manager by it, and its file is left as it is.
function bundle(pems, word) {
	if (!word?.cur || !pems[word.cur])
		return null;
	return join('', map(filter(wanted(word), s => pems[s]), s => pems[s]));
}

export { blocks, sum, held, said, wanted, lacking, bundle };
