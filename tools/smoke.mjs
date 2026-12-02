import { createKernel, fetchDistro } from "unkernel";
const t0 = Date.now();
const vm = await createKernel({ distro: await fetchDistro(process.argv[2] || "alpine"), memoryMiB: 512 });
console.log("booted in", Date.now() - t0, "ms");
for (const cmd of ["uname -a", "cat /etc/os-release | head -3", "id", "ls /", "which find awk sed grep bash"]) {
  const r = await vm.exec("sh", ["-c", cmd]);
  console.log("$", cmd, "->", r.exitCode, "\n" + r.stdout + r.stderr);
}
console.log("total", Date.now() - t0, "ms");
await vm.exec("poweroff").catch(()=>{});
process.exit(0);
