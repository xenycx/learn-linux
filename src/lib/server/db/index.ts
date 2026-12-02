import { drizzle } from 'drizzle-orm/postgres-js';
import postgres from 'postgres';
import { env } from '$env/dynamic/private';
import * as schema from './schema';

const url = env.DATABASE_URL;
if (!url) throw new Error('DATABASE_URL is not set');
export const sql = postgres(url, { max: 10 });
export const db = drizzle(sql, { schema });
export { schema };
