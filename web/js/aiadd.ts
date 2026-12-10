// The "Add provider" dialog on /admin/ai: pick a company, paste a key, pick a
// model. Base URL, kind, name and prices fill in by themselves.

type Preset = { id: string; label: string; kind: string; base: string; keyHint: string; keyUrl: string; suggest: string; note: string };
type Model = { id: string; name: string; in?: number; cached?: number; out?: number };

const dlg = document.getElementById('aiw') as HTMLDialogElement | null;
const openBtn = document.getElementById('aiw-open');
if (dlg && openBtn) {
	const presets: Preset[] = JSON.parse(document.getElementById('aiw-presets')?.textContent || '[]');
	const form = dlg.querySelector('form') as HTMLFormElement;
	const field = <T extends HTMLElement>(name: string) => form.elements.namedItem(name) as unknown as T;
	const keyIn = field<HTMLInputElement>('api_key');
	const baseIn = field<HTMLInputElement>('base_url');
	const modelSel = field<HTMLSelectElement>('model');
	const nameIn = field<HTMLInputElement>('name');
	const kindIn = field<HTMLInputElement>('kind');
	const err = dlg.querySelector<HTMLElement>('.aiw-err')!;
	const loadBtn = dlg.querySelector<HTMLButtonElement>('[data-aiw-load]')!;
	const priceLine = dlg.querySelector<HTMLElement>('.aiw-price')!;
	const filter = dlg.querySelector<HTMLInputElement>('.aiw-filter')!;
	let preset: Preset | null = null;
	let models: Model[] = [];
	let step = 1;

	const show = (n: number) => {
		step = n;
		dlg.querySelectorAll<HTMLElement>('.aiw-step').forEach((s) => (s.hidden = s.dataset.step !== String(n)));
		dlg.querySelectorAll<HTMLElement>('.aiw-steps li').forEach((li) => {
			const s = Number(li.dataset.s);
			li.classList.toggle('on', s === n);
			li.classList.toggle('done', s < n);
		});
		const focus = n === 1 ? dlg.querySelector<HTMLElement>('.aiw-preset') : n === 2 ? (preset?.id === 'custom' && !baseIn.value ? baseIn : keyIn) : modelSel;
		focus?.focus();
	};

	const reset = () => {
		form.reset();
		preset = null;
		models = [];
		err.hidden = true;
		modelSel.innerHTML = '';
		show(1);
	};

	openBtn.addEventListener('click', () => {
		reset();
		dlg.showModal();
		show(1);
	});
	dlg.querySelector('[data-aiw-close]')?.addEventListener('click', () => dlg.close());
	dlg.addEventListener('click', (e) => {
		if (e.target === dlg) dlg.close(); // backdrop
	});
	dlg.querySelectorAll('[data-aiw-back]').forEach((b) => b.addEventListener('click', () => show(step - 1)));

	// Step 1: the company.
	dlg.querySelectorAll<HTMLButtonElement>('.aiw-preset').forEach((b) =>
		b.addEventListener('click', () => {
			preset = presets.find((p) => p.id === b.dataset.preset) ?? null;
			if (!preset) return;
			dlg.querySelectorAll<HTMLElement>('[data-aiw-label]').forEach((el) => (el.textContent = preset!.label));
			const a = dlg.querySelector<HTMLAnchorElement>('[data-aiw-keyurl]')!;
			const li = dlg.querySelector<HTMLElement>('[data-aiw-keyurl-li]')!;
			li.hidden = !preset.keyUrl;
			if (preset.keyUrl) a.href = preset.keyUrl;
			keyIn.placeholder = preset.keyHint;
			const custom = preset.id === 'custom';
			dlg.querySelector<HTMLElement>('.aiw-custom')!.hidden = !custom;
			baseIn.required = custom;
			baseIn.value = custom ? '' : preset.base;
			kindIn.value = preset.kind;
			dlg.querySelector<HTMLInputElement>('[data-aiw-kind]')!.value = preset.kind === 'anthropic' ? 'Anthropic' : 'OpenAI compatible';
			err.hidden = true;
			show(2);
		}),
	);

	// Step 2: the key, checked by listing models.
	const fail = (msg: string) => {
		err.textContent = msg;
		err.hidden = false;
	};
	const load = async () => {
		if (!preset) return show(1);
		if (!keyIn.value.trim()) return fail('Paste the API key first.');
		if (preset.id === 'custom' && !baseIn.value.trim()) return fail('Give the server address first.');
		err.hidden = true;
		loadBtn.disabled = true;
		const label = loadBtn.innerHTML;
		loadBtn.textContent = 'Checking the key...';
		try {
			const r = await fetch('/admin/ai/models', {
				method: 'POST',
				headers: { 'content-type': 'application/json' },
				body: JSON.stringify({ preset: preset.id, base: baseIn.value.trim(), key: keyIn.value.trim() }),
			});
			const j = await r.json().catch(() => ({ error: `The server answered ${r.status}.` }));
			if (j.error) return fail(j.error);
			models = j.models as Model[];
			filter.value = '';
			filter.hidden = models.length < 20;
			fillOptions();
			// The newest match of the suggested family, for example the latest Sonnet.
			const fits = preset.suggest ? models.filter((m) => m.id.includes(preset!.suggest) && !m.id.includes(':')) : [];
			fits.sort((a, b) => b.id.localeCompare(a.id, 'en', { numeric: true }));
			const pick = fits[0] ?? models[0];
			modelSel.value = pick.id;
			fillModel();
			show(3);
		} catch {
			fail('Could not reach the server. Try again.');
		} finally {
			loadBtn.disabled = false;
			loadBtn.innerHTML = label;
		}
	};
	loadBtn.addEventListener('click', load);
	keyIn.addEventListener('keydown', (e) => {
		if (e.key === 'Enter') {
			e.preventDefault();
			load();
		}
	});

	// Step 3: the model fills the name and prices.
	const fillOptions = () => {
		const q = filter.value.trim().toLowerCase();
		const keep = modelSel.value;
		modelSel.innerHTML = '';
		for (const m of models) {
			if (q && !`${m.id} ${m.name}`.toLowerCase().includes(q)) continue;
			const o = document.createElement('option');
			o.value = m.id;
			o.textContent = m.name && m.name !== m.id ? `${m.name}  (${m.id})` : m.id;
			modelSel.append(o);
		}
		if ([...modelSel.options].some((o) => o.value === keep)) modelSel.value = keep;
	};
	filter.addEventListener('input', () => {
		fillOptions();
		fillModel();
	});
	const num = (v?: number) => (v === undefined || v === null ? '' : String(v));
	const fillModel = () => {
		const m = models.find((x) => x.id === modelSel.value);
		if (!m || !preset) {
			priceLine.textContent = 'No model matches the filter.';
			return;
		}
		const short = m.name && m.name !== m.id ? m.name : m.id;
		if (preset.id === 'openrouter') {
			nameIn.value = `${short.replace(/^[^:]+:\s*/, '')} (OpenRouter)`.slice(0, 60);
		} else {
			const company = preset.id === 'custom' ? '' : preset.label.replace(/\s*\(.*\)$/, '') + ' ';
			nameIn.value = (short.toLowerCase().startsWith(company.trim().toLowerCase()) ? short : company + short).slice(0, 60);
		}
		field<HTMLInputElement>('price_in').value = num(m.in);
		field<HTMLInputElement>('price_cached').value = num(m.cached);
		field<HTMLInputElement>('price_out').value = num(m.out);
		priceLine.textContent =
			m.in !== undefined && m.out !== undefined
				? `$${m.in} in, $${m.out} out per 1M tokens${m.cached !== undefined ? `, $${m.cached} cached` : ''}`
				: 'No public price for this model. Add it under "Name and prices" if you want spend numbers.';
	};
	modelSel.addEventListener('change', fillModel);
}
