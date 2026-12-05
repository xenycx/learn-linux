// The shop: buy with a confirm dialog, wear looks, and say what happened.
import { post } from './progress';
import { toast } from './celebrate';
import { ask } from './ui';

const root = document.querySelector<HTMLElement>('[data-shop]');

function fill(tpl: string, ...args: (string | number)[]) {
	return tpl.replace(/%\[(\d)\]v/g, (_, n) => String(args[Number(n) - 1] ?? ''));
}

function flashThenReload(msg: string) {
	try {
		sessionStorage.setItem('ll-flash', msg);
	} catch {}
	location.reload();
}

if (root) {
	const lang = root.dataset.lang ?? 'ka';
	const balance = () => Number(root.dataset.balance) || 0;

	root.addEventListener('click', async (e) => {
		const buy = (e.target as Element).closest<HTMLButtonElement>('[data-buy]');
		const wear = (e.target as Element).closest<HTMLButtonElement>('[data-wear]');
		if (buy) {
			const price = Number(buy.dataset.price);
			const name = buy.dataset.name ?? '';
			if (price > balance()) {
				toast(`<span>${root.dataset.tPoor ?? ''}</span>`, { kind: 'warn', ms: 3600 });
				return;
			}
			const ok = await ask({
				title: fill(root.dataset.tAsk ?? '%s', name, price),
				body: fill(root.dataset.tLeft ?? '', balance() - price),
				yes: root.dataset.tBuy
			});
			if (!ok) return;
			buy.disabled = true;
			buy.classList.add('busy');
			try {
				const r = await fetch('/api/shop/buy', { method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify({ item: buy.dataset.buy, lang }) });
				const d: { ok: boolean; msg?: string; error?: string } = await r.json().catch(() => ({ ok: false }));
				if (d.ok) flashThenReload(d.msg ?? '');
				else toast(`<span>${(d.error ?? 'Error').replace(/</g, '&lt;')}</span>`, { kind: 'warn' });
			} finally {
				buy.disabled = false;
				buy.classList.remove('busy');
			}
		} else if (wear) {
			wear.disabled = true;
			try {
				await post('/api/shop/equip', { item: wear.dataset.wear });
				location.reload();
			} catch {
				wear.disabled = false;
			}
		}
	});
}
