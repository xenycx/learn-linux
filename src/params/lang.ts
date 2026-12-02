import type { ParamMatcher } from '@sveltejs/kit';
export const match: ParamMatcher = (p) => p === 'ka' || p === 'en';
