// Writes out/manifest.json: what the lab image offers, for the AI prompts
// (so generated workbooks only use tools that exist) and the verifier.
//   node tools/manifest.mjs out/rocky9.erofs
import { createKernel } from "unkernel";
import { writeFileSync } from "node:fs";

const image = process.argv[2] || "out/rocky9.erofs";
const vm = await createKernel({ distro: image, memoryMiB: 768 });
const sh = async (cmd) => (await vm.exec("bash", ["-c", cmd], { user: "root" })).stdout.trim();

const manifest = {
  image: await sh("cat /usr/lib/kw-image"),
  os: await sh(". /etc/os-release && echo \"$PRETTY_NAME\""),
  kernel: await sh("uname -r"),
  defaultUser: "user (uid 1000, passwordless sudo)",
  packages: (await sh("rpm -qa --qf '%{NAME}\\n' | sort -u")).split("\n"),
  commands: (await sh("compgen -c | grep -E '^[a-z][a-z0-9._+-]+$' | sort -u")).split("\n"),
  offlineRepo: (await sh("dnf -q --disablerepo='*' --enablerepo=course list available 2>/dev/null | awk 'NR>1{print $1}' | sed 's/\\.[^.]*$//' | sort -u")).split("\n").filter(Boolean),
  services: (await sh("cat /etc/kw-services")).split("\n"),
};
writeFileSync("src/lib/server/ai/manifest.json", JSON.stringify(manifest, null, 2));
console.log(`${manifest.os}: ${manifest.packages.length} packages, ${manifest.commands.length} commands, repo: ${manifest.offlineRepo.join(" ")}`);
await vm.exec("poweroff", [], { user: "root" }).catch(() => {});
process.exit(0);
