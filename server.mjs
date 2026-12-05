// Starts the Go server. RivetPanel's Node runtime only allows `node` as the
// start command, so the start command is `node server.mjs` and this file runs
// bin/learnlinux. Stop signals are passed on, and its exit code is ours.
import { spawn } from 'node:child_process';

const child = spawn('./bin/learnlinux', ['serve'], { stdio: 'inherit' });
for (const sig of ['SIGTERM', 'SIGINT', 'SIGHUP']) process.on(sig, () => child.kill(sig));
child.on('error', (e) => {
	console.error(`server.mjs: cannot start bin/learnlinux: ${e.message}`);
	process.exit(1);
});
child.on('exit', (code, sig) => process.exit(code ?? (sig ? 1 : 0)));
