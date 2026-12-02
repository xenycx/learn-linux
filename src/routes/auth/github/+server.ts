import { start } from '$lib/server/oauth';
export const GET = (e) => start(e, 'github');
