# learn-linux lab image: Rocky Linux 9 (RHEL 9 compatible), aarch64,
# packed by build.sh into an unkernel distro image (erofs, label kwroot).
FROM --platform=linux/arm64 docker.io/rockylinux/rockylinux:9

# Keep man pages and docs (the container image sets tsflags=nodocs).
RUN sed -i '/^tsflags=nodocs/d' /etc/dnf/dnf.conf \
 && dnf -y install dnf-plugins-core \
 && dnf -y install --allowerasing \
      bash bash-completion coreutils findutils grep sed gawk diffutils less file tree which \
      man-db man-pages \
      tar gzip bzip2 xz zip unzip cpio \
      procps-ng psmisc lsof strace \
      util-linux sudo acl attr shadow-utils passwd policycoreutils \
      iproute iputils bind-utils nmap-ncat telnet curl wget openssh-server openssh-clients rsync openssl \
      e2fsprogs xfsprogs parted lvm2 dosfstools \
      cronie at \
      tmux vim-enhanced mc nano \
      sqlite jq git make bc hostname \
      createrepo_c \
 && (dnf -y reinstall $(rpm -qa --qf '%{NAME}\n' | grep -v -E '^(gpg-pubkey|filesystem|setup)$') >/dev/null 2>&1 || true) \
 && (mandb -q || true) \
 && dnf clean all && rm -rf /var/cache/dnf/* /var/log/dnf* /var/log/hawkey.log

# Offline package repo for dnf lessons: a few small packages that are not
# installed, downloaded with their dependencies into /opt/course/repo.
RUN mkdir -p /opt/course/repo \
 && dnf -y download --resolve --destdir /opt/course/repo \
      nmap tcpdump mtr traceroute httpd-tools words tftp ed \
 && createrepo_c -q /opt/course/repo \
 && printf '[course]\nname=Course offline repo\nbaseurl=file:///opt/course/repo\nenabled=1\ngpgcheck=0\npriority=1\n' > /etc/yum.repos.d/course.repo \
 && for r in /etc/yum.repos.d/rocky*.repo; do sed -i 's/^enabled=1/enabled=0/' "$r"; done \
 && dnf clean all

COPY files/ /

# The default user (uid 1000) with passwordless sudo, the kw-init PID 1,
# markers the unkernel base reads.
RUN useradd -m -u 1000 -G wheel -s /bin/bash user \
 && chmod 0440 /etc/sudoers.d/kw-user \
 && chmod 0755 /usr/local/sbin/* \
 && ln -sf /usr/local/sbin/kw-init /usr/sbin/init \
 && echo rocky9 > /usr/lib/kw-distro \
 && echo '[ -r /usr/lib/kw/shrc ] && . /usr/lib/kw/shrc' >> /etc/bashrc \
 && printf '%s\n' 'crond' 'atd' '/usr/sbin/sshd' > /etc/kw-services \
 && rm -f /etc/machine-id /.dockerenv \
 && touch /etc/machine-id
