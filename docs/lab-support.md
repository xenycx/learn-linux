# Lab support matrix: Rocky Linux 9.8 on unkernel (Phase 0, 2026-12-02)

Image: `out/rocky9.erofs`. Built by `rootfs/rocky9/build.sh` as erofs with zstd level 15. It is 138 MB, and the browser reads it lazily. It boots to a shell in about 50 ms in Node. Kernel: Linux 7.3.4 compiled to WebAssembly, single CPU, about 745 MiB of RAM with `memoryMiB: 768`.
Probes: `tools/lab-check.mjs`. Raw results are in `out/lab-check.json`.

| Topic | Status | Notes |
|---|---|---|
| bash, pipes, redirection, heredocs, variables | real | bash 5.1.8 |
| files, links, stat, tree, du, file | real | |
| find, grep/regex, sed, gawk 5.1, cut/sort/uniq/tr/diff | real | GNU versions, same as RHEL |
| archives: tar, gzip, bzip2, xz, zip/unzip, cpio | real | |
| man pages | real | man-db with full pages |
| permissions, umask, users (useradd/passwd/userdel), sudo | real | `user` has passwordless sudo |
| ACL (setfacl/getfacl) | real | |
| processes, signals, jobs, nice, nohup, top, /proc, lsof, strace | real | |
| cron and at | real | crond and atd are started by kw-init |
| loop devices, ext4, parted, fdisk, lsblk, blkid, findmnt, mount | real | ext2/3/4, vfat, exfat, iso9660 and squashfs only |
| xfs | **concept** | xfs is not in the kernel |
| LVM (pvcreate/vgcreate/lvcreate) | **concept** | no device-mapper |
| networking: ip, ss, nc, telnet, curl over loopback | partial | loopback only; no internet without a Wisp proxy |
| ssh, scp, rsync to localhost | real | sshd is started by kw-init |
| dnf/rpm | real (offline) | local `course` repo: nmap, tcpdump, mtr, traceroute, httpd-tools, words, tftp, ed… |
| systemctl, journalctl, hostnamectl, timedatectl | **concept** | systemd can't be PID 1 |
| SELinux | **concept** | `getenforce` reports Disabled |
| firewalld, nftables, iptables | **concept** | no netfilter in the kernel |
| kernel modules (lsmod/modprobe) | **concept** | no loadable modules; dmesg works |
| tmux, vim 8.2, nano, mc, sqlite3, jq, git, openssl, checksums | real | |

The generator prompt (`tools/ai/prompts.mjs`) gets these limits, so the AI plans `lab: "concept"` days for topics marked **concept** and teaches them with quizzes instead of terminal tasks.

## Notes
- erofs **must** use zstd. lz4 fails with ENOMEM on this kernel, which has no `vmap`. Alpine's mkfs.erofs has no zstd, so the build uses Fedora's erofs-utils 1.9.4.
- Image size: 138 MB, made up of the base packages plus man pages plus the offline repo. Trimming (locales, docs we don't need, gconv) is planned for Phase 5.

# AI generation test (`tools/spike-generate.mjs`, model `deepseek-flash`)

Course: "Shell basics", 5 days. The planner returned 5 days that build on each other, with concept ids such as `cmd.ls.flag.a` and `bash.tilde`.

| Step | Result |
|---|---|
| Plan | 18 s, 3.1k output tokens |
| Day 1 (no known concepts) | 6 exercises and 7 examples, all verified on the first run |
| Day 2 (5 known concepts from Day 1) | `day2-filetype`'s check failed after the solution; the AI repaired it once; then all 6 exercises passed |
| Memory | Day 2 reinforces `cmd.cd`, `cmd.ls` and `cmd.pwd` and refers back to them instead of teaching them again |

- **Cost:** about 71k output tokens (about 40k of them reasoning) and 39k input tokens in total, which is roughly $0.02 per workbook at the Flash price.
- **Time:** about 100 s per workbook, plus about 75 s per repair round.
- Output files are in `out/spike/`: `plan.json`, `day-1.json`, `day-2.json` and `usage.json`.

**Lessons for Phase 1**
- Allow at least 32k output tokens. At 8k, Day 1 came back empty because of the reasoning tokens.
- The model sometimes leaves out `"type"` on `challenge`. The schema now fills it in.
- Reference solutions sometimes use tools that haven't been taught yet, such as `awk` on Day 2. The prompt needs to restrict solutions to known concepts plus today's.
