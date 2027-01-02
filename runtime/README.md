# DroidVE headless Linux runtime

Build with `scripts/build_runtime.sh --all` from the repository root. The host
build needs a C++20 compiler, CMake, Ninja and zlib development files. The
Android build targets arm64-v8a API 29 with NDK r29. The script uses
``${DROIDVE_WORK_DIR:-.droidve-work}/{build,out}`` and reports a fallback to
`.runtime-work/{build,out}` if the work root is read-only.

```sh
droidve-runtime --root /path/to/inst1/rootfs --instance-id inst1 \
    --cwd /srv --hostname node-one -- /bin/server
```

Use a separate writable rootfs and a unique ID per live instance. IDs accept
1–64 ASCII letters, digits, dots, underscores or hyphens and default to the
launcher PID. The directory defaults to `/`. The optional hostname changes
guest `uname().nodename` and `HOSTNAME`. It leaves the host UTS namespace and
`/proc/sys/kernel/hostname` unchanged.

## Same-UID audit

- `main.cpp` and `state.hpp` keep state per process. The guest inherits the
  launcher environment with `DROIDVE_INSTANCE_ID`, `PWD` and `TMPDIR=/tmp`
  set at startup. Supply a minimal environment and separate log paths.
  The runtime creates no PID files, lock files or host temporary files.
- `path.*` and `fakeroot.*` map ordinary files, including guest temporary,
  PID and lock files, to the rootfs. Metadata lives on the corresponding
  inodes. Avoid writable hard links across roots. Selected devices, procfs,
  sysfs and an optional `--phone` directory expose host resources.
  `/proc/self/cmdline` returns the guest argv, `/proc/self/auxv` and
  `prctl(PR_GET_AUXV)` return the guest auxiliary vector, and
  `/proc/self/maps` rewrites host paths to guest paths. The runtime
  executable mapping is shown as the guest program. Emulated exec updates
  none of those kernel records. Ubuntu 26.04 uutils reads `AT_EXECFN`
  through `PR_GET_AUXV`.
- Guest `sigaltstack` requests smaller than the SIGSYS handler stack are
  enlarged to 256 KiB. The handler still reports the stack the guest asked
  for. Rust runtimes install a minimum-size alternate stack, and path
  translation does not fit on it.
- `sysvshm.*` uses an anonymous shared table and futex per launch, inherited
  across fork and retained across emulated exec. Backing files live under
  guest `/dev/shm/.plx-sysv-<id>-<shmid>`. There are no named memfds.
  Guests should detach and remove segments. Abrupt exits can leave files
  until the same ID reuses the segment number or the rootfs is removed.
- `dispatch.cpp` and `seccomp.*` translate UNIX bind/connect paths and
  prefix explicit abstract names with `droidve:<id>:`. Names exceeding
  the kernel limit after prefixing fail with `ENAMETOOLONG`. Autobind,
  address reporting and unconnected datagram sends use kernel semantics.
  TCP and UDP share the host port space. Allocate distinct ports.
- `elf_loader.*`, `arch.hpp` and `rt_util.hpp` use process-local mappings,
  registers and syscall helpers. The Android fixed image address is private
  to each process. The unused upstream `oldlinux.hpp` contains declarations
  only and is outside the build.
- The guest runs in the launcher PID and leads its own process group. Send
  SIGTERM to the group with `kill(-pid, SIGTERM)` and wait for the leader.
  The kernel delivers it directly to group members. Run foreground services
  that reap children. Processes that detach or ignore SIGTERM require
  separate supervision.

This is a compatibility layer for trusted guests. It provides no security
boundary between processes sharing a UID.

## Integration test

Run `runtime/tests/test_multi_instance.sh` with Python 3, a C compiler and
static libc installed. It requires loopback ports 13001 and 18001, abstract
UNIX sockets and permission to install seccomp filters. The optional
`--pipes` mode exercises the same lifecycle without socket coverage.
