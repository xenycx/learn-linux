import { enabledProviders } from '$lib/server/auth';
import type { Lang } from '$lib/i18n';
import { linuxUsername } from '$lib/vm/personalize';

export const load = ({ params, locals, cookies }) => {
	const lang = params.lang as Lang;
	if (cookies.get('lang') !== lang) cookies.set('lang', lang, { path: '/', maxAge: 31536000, httpOnly: false });
	const u = locals.user;
	return {
		lang,
		user: u ? { id: u.id, name: u.name, email: u.email, avatar: u.avatar, role: u.role, username: u.username ?? linuxUsername(u.email, u.name) } : null,
		providers: enabledProviders()
	};
};
