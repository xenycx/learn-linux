// Copied from src/lib/vm/personalize.ts (the server verifier uses the same script).
// Makes the lab feel like the learner's own machine. Shared by the browser
// lab and the server verifier.
//
// uid 1000 gets the learner's username as its PRIMARY name (first passwd
// line), and "user" stays as an alias of the same uid. So whoami, the
// prompt and ls -l show the learner's name, while exercises that use
// /home/user, `chown user:user` or run as "user" keep working.

const RESERVED = new Set(['root', 'bin', 'daemon', 'adm', 'lp', 'sync', 'shutdown', 'halt', 'mail', 'operator', 'games', 'ftp', 'nobody', 'sshd', 'user', 'wheel', 'tss', 'systemd', 'dbus']);

/** A valid Linux login name from a GitHub login, email or display name. */
export function linuxUsername(...candidates: (string | null | undefined)[]): string {
	for (const c of candidates) {
		if (!c) continue;
		let s = c.split('@')[0].toLowerCase().normalize('NFKD').replace(/[^a-z0-9_-]+/g, '');
		s = s.replace(/^[^a-z_]+/, '').slice(0, 24);
		if (s.length >= 2 && !RESERVED.has(s)) return s;
	}
	return 'learner';
}

const q = (s: string) => `'${s.replace(/'/g, `'\\''`)}'`;

/** Bash, run as root after boot. Idempotent; safe to run on every boot. */
export function personalizeScript(username: string, displayName: string, hostname = 'rocky9'): string {
	const n = linuxUsername(username);
	const gecos = displayName.replace(/[:\n]/g, ' ').slice(0, 60);
	return `set -e
n=${q(n)}; g=${q(gecos)}
# Drop earlier aliases of uid 1000 (another learner on this browser), keep "user".
sed -i '/^[^:]*:x:1000:1000:/{/^user:/!d}' /etc/passwd
old=$(cat /etc/learn-alias 2>/dev/null || true)
if [ -n "$old" ] && [ "$old" != "$n" ]; then sed -i "/^$old:/d" /etc/shadow; fi
echo "$n" > /etc/learn-alias
grep -q "^$n:" /etc/passwd || sed -i "/^user:/i $n:x:1000:1000:$g:/home/user:/bin/bash" /etc/passwd
grep -q "^$n:" /etc/shadow || sed -i "/^user:/i $n:*:20000:0:99999:7:::" /etc/shadow
# Same for the group, so ls -l shows "name name".
sed -i '/^[^:]*:x:1000:/{/^user:/!d}' /etc/group
grep -q "^$n:" /etc/group || sed -i "/^user:/i $n:x:1000:" /etc/group
printf '%s ALL=(ALL:ALL) NOPASSWD: ALL\\n' "$n" > /etc/sudoers.d/learner && chmod 0440 /etc/sudoers.d/learner
hostname ${q(hostname)} 2>/dev/null || true
echo ${q(hostname)} > /etc/hostname
# RHEL-style prompt: [name@rocky9 dir]$ with colours.
cat > /etc/profile.d/zz-learn.sh <<'EOF'
PS1='\\[\\e[38;5;214m\\][\\u@\\h \\[\\e[0m\\]\\W\\[\\e[38;5;214m\\]]\\$\\[\\e[0m\\] '
export PS1
EOF
grep -q zz-learn /etc/bashrc || echo '[ -r /etc/profile.d/zz-learn.sh ] && . /etc/profile.d/zz-learn.sh' >> /etc/bashrc
`;
}

/** An Oracle account (GET /api/oracle/account). */
export type OracleCreds = { user: string; pass: string; epoch: number; lab: string; remote: string };

/**
 * Oracle subject: mounts sqlplus (the read-only disk labelled kworacle at
 * /opt/oracle) and, with an account, writes the connect aliases LAB and
 * REMOTE and the learner's ORA_USER and ORA_PASS. Run as root; idempotent.
 * In the lab the database is the host "oracle" (the app's proxy opens only it).
 */
export function oracleScript(c: OracleCreds | null): string {
	const svc = (x: string, d: string) => String(x || '').replace(/[^A-Za-z0-9_]/g, '') || d;
	const tns = (alias: string, name: string) =>
		`${alias} =\n  (DESCRIPTION =\n    (ADDRESS = (PROTOCOL = TCP)(HOST = oracle)(PORT = 1521))\n    (CONNECT_DATA = (SERVER = DEDICATED)(SERVICE_NAME = ${name}))\n  )\n`;
	let s = `set -e
mkdir -p /opt/oracle /etc/oracle
if ! mountpoint -q /opt/oracle; then mount -t erofs -o ro "$(blkid -L kworacle)" /opt/oracle; fi
ln -sf /opt/oracle/bin/sqlplus /usr/local/bin/sqlplus
h=$(hostname); grep -qw "$h" /etc/hosts || echo "127.0.0.1 $h" >> /etc/hosts
printf '%s\\n' 'NAMES.DIRECTORY_PATH = (TNSNAMES, EZCONNECT)' > /etc/oracle/sqlnet.ora
`;
	if (c) {
		s += `cat > /etc/oracle/tnsnames.ora <<'ORA'
${tns('LAB', svc(c.lab, 'FREEPDB1'))}
${tns('REMOTE', svc(c.remote, 'REMOTEPDB'))}ORA
cat > /etc/profile.d/oracle.sh <<'ORA'
export ORA_USER=${q(c.user)}
export ORA_PASS=${q(c.pass)}
export TNS_ADMIN=/etc/oracle
ORA
chmod 644 /etc/profile.d/oracle.sh /etc/oracle/*.ora
`;
	}
	return s;
}

/** The environment every command gets on an Oracle lab. */
export const oracleEnv = (c: OracleCreds | null): Record<string, string> => (c ? { ORA_USER: c.user, ORA_PASS: c.pass, TNS_ADMIN: '/etc/oracle' } : {});
