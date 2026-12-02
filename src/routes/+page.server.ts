import { redirect } from '@sveltejs/kit';
export const load = ({ cookies, locals }) => {
	const lang = cookies.get('lang') ?? locals.user?.lang ?? 'ka';
	redirect(307, `/${lang === 'en' ? 'en' : 'ka'}`);
};
