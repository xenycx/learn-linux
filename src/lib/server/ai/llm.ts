// OpenAI-compatible chat client (DeepSeek by default) in JSON mode. Every
// call is recorded in ai_calls with tokens and an estimated cost.
import { env } from '$env/dynamic/private';
import { db, schema } from '../db';

const price = () => ({
	in: Number(env.AI_PRICE_IN ?? 0.15), // USD per 1M input tokens (cache miss)
	cached: Number(env.AI_PRICE_CACHED ?? 0.003),
	out: Number(env.AI_PRICE_OUT ?? 0.6)
});

export type Msg = { role: 'system' | 'user' | 'assistant'; content: string };

export async function chatJSON<T = unknown>(
	messages: Msg[],
	{ label = 'call', jobId, temperature = 0.4, maxTokens = 32000, retries = 2 }: { label?: string; jobId?: number; temperature?: number; maxTokens?: number; retries?: number } = {}
): Promise<T> {
	// Tests only: AI_FAKE=1 makes every model call fail at once, with no cost.
	if (env.AI_FAKE === '1') throw new Error(`${label}: AI_FAKE=1, model calls are off`);
	const key = env.AI_API_KEY;
	if (!key) throw new Error('AI_API_KEY is not set');
	const base = env.AI_BASE_URL || 'https://api.deepseek.com';
	const model = env.AI_MODEL || 'deepseek-flash';
	for (let attempt = 0; ; attempt++) {
		const t0 = Date.now();
		const res = await fetch(`${base}/chat/completions`, {
			method: 'POST',
			headers: { 'content-type': 'application/json', authorization: `Bearer ${key}` },
			body: JSON.stringify({ model, messages, temperature, max_tokens: maxTokens, response_format: { type: 'json_object' } }),
			signal: AbortSignal.timeout(15 * 60_000)
		});
		if (!res.ok) {
			const text = await res.text();
			if ((res.status === 429 || res.status >= 500) && attempt < retries) {
				await new Promise((r) => setTimeout(r, 5000 * (attempt + 1)));
				continue;
			}
			throw new Error(`${label}: AI HTTP ${res.status} ${text.slice(0, 300)}`);
		}
		const body = await res.json();
		const u = body.usage ?? {};
		const cached = u.prompt_cache_hit_tokens ?? 0;
		const p = price();
		const cost = (((u.prompt_tokens ?? 0) - cached) * p.in + cached * p.cached + (u.completion_tokens ?? 0) * p.out) / 1e6;
		await db.insert(schema.aiCalls).values({
			jobId,
			label,
			model: body.model ?? model,
			tokensIn: u.prompt_tokens ?? 0,
			tokensCached: cached,
			tokensOut: u.completion_tokens ?? 0,
			costUsd: cost,
			ms: Date.now() - t0
		});
		const choice = body.choices?.[0] ?? {};
		const text: string = choice.message?.content ?? '';
		try {
			return JSON.parse(text) as T;
		} catch {
			if (attempt >= retries) throw new Error(`${label}: no JSON from the model (finish_reason=${choice.finish_reason}, ${text.length} chars)`);
		}
	}
}
