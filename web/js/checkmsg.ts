// Check scripts are shared by both languages, so their messages are written
// in both on one line: "ჯერ არა: ... / Not yet: ...". The page shows only
// the half in its own language. Lines without such a pair stay as they are.
const KA = /[Ⴀ-ჿ]/;

export function pickLang(line: string, lang: string): string {
	let at = line.indexOf(' / ');
	while (at >= 0) {
		const a = line.slice(0, at).trim();
		const b = line.slice(at + 3).trim();
		// Georgian on one side, none on the other: that is the language split.
		if (a && b && KA.test(a) !== KA.test(b)) {
			const ka = KA.test(a) ? a : b;
			const en = KA.test(a) ? b : a;
			return lang === 'ka' ? ka : en;
		}
		at = line.indexOf(' / ', at + 3);
	}
	return line;
}

// checkMessage turns a failed check's output into the short message the page shows.
export function checkMessage(out: string, lang: string, fallback: string): string {
	const lines = out.trim().split('\n').slice(-3);
	return lines.map((l) => pickLang(l, lang)).join('\n') || fallback;
}
