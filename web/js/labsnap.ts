// A saved copy of the running lab machine (its memory) in IndexedDB, so a
// refresh or the next page resumes it in well under a second instead of
// booting again. The data disk is not copied: unkernel refuses a restore
// when the disk was written after the snapshot, and the page boots then.

const DB = 'learnlinux-snap';
const STORE = 'snap';
const SLOT = 'lab';

/** What the restore must match, besides what unkernel checks itself (kernel, disks, devices). */
export type SnapMeta = { key: string; at: number; bytes: number };
type Rec = SnapMeta & { data: Blob };

function open(): Promise<IDBDatabase> {
	return new Promise((res, rej) => {
		const r = indexedDB.open(DB, 1);
		r.onupgradeneeded = () => r.result.createObjectStore(STORE);
		r.onsuccess = () => res(r.result);
		r.onerror = () => rej(r.error);
		r.onblocked = () => rej(new Error('snapshot store blocked'));
	});
}

async function run<T>(mode: IDBTransactionMode, f: (s: IDBObjectStore) => IDBRequest<T>): Promise<T> {
	const db = await open();
	try {
		return await new Promise<T>((res, rej) => {
			const tx = db.transaction(STORE, mode, { durability: 'relaxed' });
			const req = f(tx.objectStore(STORE));
			tx.oncomplete = () => res(req.result);
			tx.onerror = () => rej(tx.error);
			tx.onabort = () => rej(tx.error ?? new Error('aborted'));
		});
	} finally {
		db.close();
	}
}

export async function loadSnap(): Promise<{ meta: SnapMeta; data: Blob } | null> {
	try {
		const r = (await run('readonly', (s) => s.get(SLOT))) as Rec | undefined;
		return r?.data ? { meta: { key: r.key, at: r.at, bytes: r.bytes }, data: r.data } : null;
	} catch {
		return null;
	}
}

export async function saveSnap(key: string, bytes: Uint8Array): Promise<void> {
	const rec: Rec = { key, at: Date.now(), bytes: bytes.byteLength, data: new Blob([bytes as BlobPart]) };
	await run('readwrite', (s) => s.put(rec, SLOT));
}

export async function dropSnap(): Promise<void> {
	await run('readwrite', (s) => s.delete(SLOT)).catch(() => {});
}
