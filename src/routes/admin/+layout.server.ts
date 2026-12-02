import { requireAdmin } from '$lib/server/guard';
export const load = (event) => {
	const u = requireAdmin(event);
	return { admin: { name: u.name, email: u.email } };
};
