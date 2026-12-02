import { drizzle } from 'drizzle-orm/postgres-js';
import postgres from 'postgres';
import { env } from '$env/dynamic/private';
import { building } from '$app/environment';
import * as schema from './schema';

// The build imports server modules to analyse routes; there is no database
// then. postgres() connects lazily, so a placeholder URL is never used.
const url = env.DATABASE_URL || (building ? 'postgres://build@localhost/build' : '');
if (!url) throw new Error('DATABASE_URL is not set');
export const sql = postgres(url, { max: 10 });
export const db = drizzle(sql, { schema });
export { schema };
