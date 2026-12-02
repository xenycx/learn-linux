// Phase 0: boots a distro image in Node unkernel and runs one probe per
// course topic. Prints a support matrix (JSON to out/lab-check.json).
//   node tools/lab-check.mjs out/rocky9.erofs
import { createKernel, fetchDistro } from "unkernel";
import { writeFileSync, mkdirSync } from "node:fs";

const image = process.argv[2] || "out/rocky9.erofs";
const distro = image.endsWith(".erofs") || image.endsWith(".ext4") ? image : await fetchDistro(image);

// [topic, user, script]. Exit 0 = works.
const probes = [
  ["os-release", "user", "cat /etc/os-release | head -4"],
  ["hostnamectl", "root", "hostnamectl"],
  ["shell/bash", "user", "bash --version | head -1 && echo $((2+3)) && x=$(echo hi) && [ $x = hi ]"],
  ["pipes+redirect", "user", "seq 1 5 | tac > /tmp/a && wc -l < /tmp/a && cat <<E\nheredoc ok\nE"],
  ["files", "user", "mkdir -p ~/d/e && touch ~/d/f && cp ~/d/f ~/d/g && mv ~/d/g ~/d/h && ln -s ~/d/h ~/d/l && stat -c %F ~/d/l && rm -r ~/d"],
  ["tree/du/file", "user", "tree -L 1 /etc | tail -1 && du -sh /usr/share 2>/dev/null | tail -1 && file /bin/bash"],
  ["find", "user", "find /etc -maxdepth 1 -name '*.conf' -type f -newer /etc/hostname -o -size +1k | head -3"],
  ["grep/regex", "user", "grep -E -c '^[a-z]+:' /etc/passwd && grep -rl root /etc 2>/dev/null | head -1"],
  ["sed/awk", "user", "awk -F: '$3>=1000{print $1}' /etc/passwd && echo abc | sed 's/b/X/' && awk --version | head -1"],
  ["text tools", "user", "printf 'b\\na\\nb\\n' | sort | uniq -c && echo a:b | cut -d: -f2 && echo abc | tr a-z A-Z && diff <(echo 1) <(echo 2); true"],
  ["archives", "user", "cd /tmp && mkdir -p z && echo x > z/f && tar czf z.tgz z && tar tzf z.tgz && zip -qr z.zip z && unzip -l z.zip | tail -1 && xz -k z.tgz && bzip2 -k z.tgz"],
  ["man pages", "user", "MANPAGER=cat man -P cat ls | head -5"],
  ["permissions", "user", "touch /tmp/p && chmod 640 /tmp/p && stat -c %a /tmp/p && umask"],
  ["sudo/users", "user", "sudo -n useradd -m alice && id alice && sudo -n passwd -d alice >/dev/null && sudo -n userdel -r alice"],
  ["acl", "user", "touch /tmp/acl && setfacl -m u:nobody:r /tmp/acl && getfacl /tmp/acl | grep nobody"],
  ["selinux", "root", "getenforce && sestatus | head -2 && ls -Z /etc/passwd"],
  ["processes", "user", "sleep 30 & p=$!; ps -o pid,stat,cmd -p $p && kill -STOP $p && kill -CONT $p && kill $p && pgrep -c bash; top -bn1 | head -5"],
  ["jobs/nohup", "user", "nohup sleep 1 >/dev/null 2>&1 & wait && nice -n 5 true && echo ok"],
  ["/proc,lsof", "user", "cat /proc/loadavg && free -m | head -2 && lsof -p $$ | head -3 && uptime"],
  ["systemctl", "root", "systemctl --version | head -1 && systemctl status crond 2>&1 | head -3"],
  ["journalctl", "root", "journalctl -n 3 --no-pager"],
  ["crond/atd", "root", "pgrep -l crond && pgrep -l atd && echo 'echo at-ok > /tmp/at' | at now 2>&1 && sleep 2 && cat /tmp/at"],
  ["disks/ext4 loop", "root", "truncate -s 64M /tmp/d.img && mkfs.ext4 -q /tmp/d.img && mkdir -p /mnt/t && mount -o loop /tmp/d.img /mnt/t && df -h /mnt/t && umount /mnt/t"],
  ["parted/fdisk", "root", "truncate -s 64M /tmp/p.img && parted -s /tmp/p.img mklabel gpt mkpart p ext4 1MiB 100% && parted -s /tmp/p.img print | tail -2 && fdisk -l /tmp/p.img | head -2"],
  ["xfs", "root", "truncate -s 320M /tmp/x.img && mkfs.xfs -q /tmp/x.img && mount -o loop /tmp/x.img /mnt/t && df -T /mnt/t && umount /mnt/t"],
  ["lvm", "root", "truncate -s 128M /tmp/l.img && L=$(losetup -f --show /tmp/l.img) && pvcreate -q $L && vgcreate -q vg0 $L && lvcreate -q -L 32M -n lv0 vg0 && lvs && vgremove -fq vg0"],
  ["lsblk/blkid", "root", "lsblk | head -5 && blkid | head -3 && findmnt / "],
  ["network ip", "user", "ip -br addr && ip route && cat /etc/resolv.conf | head -2"],
  ["ss/nc loopback", "user", "(nc -l 127.0.0.1 9999 > /tmp/nc.out &) ; sleep 1; ss -ltn | grep 9999 && echo hello | nc 127.0.0.1 9999 && sleep 1 && grep hello /tmp/nc.out"],
  ["telnet", "user", "which telnet"],
  ["firewalld/nft", "root", "nft list ruleset && iptables -L | head -2"],
  ["ssh localhost", "user", "pgrep -l sshd && ssh-keygen -q -t ed25519 -N '' -f ~/.ssh/id_ed25519 <<<y >/dev/null; cat ~/.ssh/id_ed25519.pub >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys && ssh -o StrictHostKeyChecking=no -o BatchMode=yes localhost 'echo ssh-ok'"],
  ["rsync", "user", "mkdir -p /tmp/r1 && echo x > /tmp/r1/f && rsync -a /tmp/r1/ /tmp/r2/ && ls /tmp/r2"],
  ["dnf/rpm offline", "root", "rpm -q bash && dnf -y install ed 2>&1 | tail -2 && rpm -q ed && dnf -q list available | head -5"],
  ["sysinfo", "user", "uname -r && lscpu | head -3 && cat /etc/redhat-release && date"],
  ["tmux", "user", "tmux new -d -s t 'sleep 5' && tmux ls && tmux kill-server"],
  ["vim/nano", "user", "vim -es -c 'put =\"vim-ok\"' -c 'wq! /tmp/v' && cat /tmp/v && which nano"],
  ["checksums/openssl", "user", "echo hi | sha256sum && echo hi | base64 && openssl rand -hex 4"],
  ["strace", "user", "strace -c true 2>&1 | tail -2"],
  ["sqlite/jq/git", "user", "sqlite3 :memory: 'select 1+1' && echo '{\"a\":1}' | jq .a && git --version"],
  ["dmesg/modules", "root", "dmesg | tail -2 && lsmod | head -2"],
  ["mc", "user", "mc --version | head -1"],
];

const t0 = Date.now();
const vm = await createKernel({ distro, memoryMiB: 768 });
const bootMs = Date.now() - t0;
console.log(`booted ${image} in ${bootMs} ms`);
const results = [];
for (const [topic, user, script] of probes) {
  const s = Date.now();
  let r;
  try {
    r = await vm.exec("bash", ["-c", "set -o pipefail; " + script], { user, timeout: 30000, signal: AbortSignal.timeout(60000) });
  } catch (e) {
    r = { exitCode: -1, stdout: "", stderr: String(e?.message || e) };
  }
  const ok = r.exitCode === 0;
  const out = (r.stdout + r.stderr).trim().split("\n").slice(-4).join(" | ").slice(0, 220);
  results.push({ topic, ok, exitCode: r.exitCode, ms: Date.now() - s, out });
  console.log(`${ok ? "PASS" : "FAIL"} ${topic.padEnd(18)} ${String(Date.now() - s).padStart(5)}ms  ${out}`);
}
mkdirSync("out", { recursive: true });
writeFileSync("out/lab-check.json", JSON.stringify({ image, bootMs, results }, null, 2));
await vm.exec("poweroff", [], { user: "root" }).catch(() => {});
process.exit(0);
