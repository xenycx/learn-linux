// Admin: live job card (polls every 2 s while something runs), and
// buttons that show their own pending state after a click.

type Progress = { step: string; current: number; total: number; label: string; at: number };
type Live = {
	job: { id: number; type: string; courseId?: number; dayId?: number; progress: Progress | null; log: string[]; since: number } | null;
	queued: number;
	done: number[];
};

const box = document.getElementById('live') as HTMLElement | null;
const names: Record<string, string> = {
	plan_course: 'Planning a course',
	write_day: 'Writing a day',
	translate_day: 'Translating a day',
	generate_course: 'Writing a course',
	suggest_courses: 'Asking the AI for ideas',
	write_review: 'Writing a review workbook',
	placement_bank: 'Writing a placement test',
	recheck_days: 'Re-checking days in the lab'
};

const bar = (a: number, b: number, w = 20) => {
	const n = b > 0 ? Math.min(w, Math.floor((a * w) / b)) : 0;
	return '[' + '#'.repeat(n) + '-'.repeat(w - n) + ']';
};
const clock = (ms: number) => {
	const s = Math.max(0, Math.floor(ms / 1000));
	return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
};
const esc = (s: string) => s.replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' })[c]!);

let seen = new Set<number>();
let wasRunning = false;
let last: Live | null = null;

function draw() {
	if (!box) return;
	const j = last?.job;
	if (!j) {
		box.hidden = true;
		return;
	}
	const p = j.progress;
	box.hidden = false;
	box.innerHTML = `<div class="live-top"><span class="dot"></span><b>${esc(p?.label || names[j.type] || j.type)}</b>
		<a class="mono" href="/admin/jobs/${j.id}">#${j.id} ${esc(j.type)}</a>
		<span class="mono dim">${clock(Date.now() - j.since)}</span>
		${last!.queued ? `<span class="mono dim">${last!.queued} waiting</span>` : ''}</div>
		${p && p.total ? `<div class="mono live-bar">${bar(p.current, p.total)} ${p.current}/${p.total}</div>` : ''}
		<pre class="mono live-log">${j.log.map(esc).join('\n')}</pre>`;
}

async function poll() {
	try {
		const r = await fetch('/admin/api/live', { cache: 'no-store' });
		if (r.ok) {
			last = (await r.json()) as Live;
			const fresh = last.done.filter((id) => !seen.has(id));
			last.done.forEach((id) => seen.add(id));
			draw();
			// A job ended while this page was open: reload once to show the result.
			if (wasRunning && fresh.length && !document.querySelector('form :focus, details[open] form')) location.reload();
			wasRunning = !!last.job || last.queued > 0;
		}
	} catch {
		/* offline: try again later */
	}
	setTimeout(poll, last?.job || last?.queued ? 2000 : 8000);
}

if (box) {
	void fetch('/admin/api/live', { cache: 'no-store' })
		.then((r) => r.json())
		.then((l: Live) => {
			l.done.forEach((id) => seen.add(id));
			last = l;
			wasRunning = !!l.job || l.queued > 0;
			draw();
		})
		.finally(() => setTimeout(poll, 2000));
	setInterval(draw, 1000);
}

// Pending state: the clicked button says what is happening and stays disabled.
document.addEventListener('submit', (e) => {
	const f = e.target as HTMLFormElement;
	const b = (e.submitter as HTMLButtonElement | null) ?? f.querySelector('button');
	if (!b || e.defaultPrevented) return;
	if (b.dataset.pending) b.textContent = b.dataset.pending;
	setTimeout(() => (b.disabled = true));
});
