// Modified for DroidVE on 2026-12-30. See NOTICE for upstream attribution.
#include "elf_loader.hpp"

#include <signal.h>
#include <errno.h>
#include <fcntl.h>
#include <elf.h>
#include <linux/auxvec.h>
#include <sys/mman.h>
#include <sys/prctl.h>

#include "arch.hpp"
#include "path.hpp"
#include "rt_util.hpp"
#include "state.hpp"

namespace plx {

namespace {

constexpr size_t kStagingSize = 1024 * 1024;
constexpr size_t kArgsAreaSize = 512 * 1024;
constexpr size_t kMapsBufSize = 256 * 1024;
constexpr size_t kGuestStackSize = 8 * 1024 * 1024;
constexpr size_t kMaxArgs = 1024;
constexpr size_t kMaxEnvs = 1024;
constexpr size_t kMaxPhdrs = 64;
constexpr size_t kMaxAux = 32;
constexpr int kMaxShebangDepth = 4;

struct KernelSigaction {
    uint64_t handler;
    uint64_t flags;
    uint64_t restorer;
    uint64_t mask;
};

struct Dirent64 {
    uint64_t d_ino;
    int64_t d_off;
    uint16_t d_reclen;
    uint8_t d_type;
    char d_name[];
};

struct LoadedElf {
    uint64_t load_bias;
    uint64_t entry;
    uint64_t phdr_addr;
    uint16_t phent;
    uint16_t phnum;
    char interp[kMaxPath];
    bool has_interp;
};

struct ExecScratch {
    char* arg_list[kMaxArgs];
    char* env_list[kMaxEnvs];
    char* arg_ptrs[kMaxArgs];
    char* env_ptrs[kMaxEnvs];
    char cur_guest[kMaxPath];
    char main_host[kMaxPath];
    char main_vpath[kMaxPath];
    char interp[kMaxPath];
    char shebang_arg[kMaxPath];
    char interp_host[kMaxPath];
    char host_tmp[kMaxPath];
    Elf64_Ehdr main_ehdr;
    Elf64_Phdr main_phdrs[kMaxPhdrs];
    LoadedElf main_elf;
    Elf64_Ehdr interp_ehdr;
    Elf64_Phdr interp_phdrs[kMaxPhdrs];
    LoadedElf interp_elf;
    char args_area[kArgsAreaSize];
    char maps_buf[kMapsBufSize];
};
static_assert(sizeof(ExecScratch) <= kStagingSize);

bool overlaps_any(const AddrRange* ranges, size_t count, uint64_t start, uint64_t end) {
    for (size_t i = 0; i < count; ++i) {
        if (start < ranges[i].end && end > ranges[i].start) return true;
    }
    return false;
}

bool read_all_file(int fd, void* buf, size_t cap, size_t& out_len) {
    auto* dst = static_cast<uint8_t*>(buf);
    size_t total = 0;
    while (total < cap) {
        long r = raw_syscall3(__NR_read, fd, reinterpret_cast<long>(dst + total), static_cast<long>(cap - total));
        if (r == -EINTR) continue;
        if (r < 0) return false;
        if (r == 0) break;
        total += static_cast<size_t>(r);
    }
    out_len = total;
    return true;
}

bool pread_exact(int fd, void* buf, size_t n, uint64_t off) {
    auto* dst = static_cast<uint8_t*>(buf);
    size_t done = 0;
    while (done < n) {
        long r = raw_syscall4(__NR_pread64, fd, reinterpret_cast<long>(dst + done),
                              static_cast<long>(n - done), static_cast<long>(off + done));
        if (r == -EINTR) continue;
        if (r <= 0) return false;
        done += static_cast<size_t>(r);
    }
    return true;
}

int parse_shebang(const uint8_t* hdr, size_t len, char* interp_out, size_t icap, char* arg_out, size_t acap, bool& has_arg) {
    has_arg = false;
    if (len < 3 || hdr[0] != '#' || hdr[1] != '!') return 0;

    size_t end = 2;
    while (end < len && hdr[end] != '\n' && hdr[end] != '\r') ++end;
    size_t p = 2;
    while (p < end && (hdr[p] == ' ' || hdr[p] == '\t')) ++p;
    if (p >= end) return -ENOEXEC;

    size_t istart = p;
    while (p < end && hdr[p] != ' ' && hdr[p] != '\t') ++p;
    size_t ilen = p - istart;
    if (ilen == 0 || ilen + 1 > icap) return -ENOEXEC;
    rt_memcpy(interp_out, hdr + istart, ilen);
    interp_out[ilen] = '\0';

    while (p < end && (hdr[p] == ' ' || hdr[p] == '\t')) ++p;
    if (p < end) {
        // Trim trailing spaces/tabs from optional argument.
        size_t aend = end;
        while (aend > p && (hdr[aend - 1] == ' ' || hdr[aend - 1] == '\t')) --aend;
        size_t alen = aend - p;
        if (alen > 0) {
            if (alen + 1 > acap) return -ENOEXEC;
            rt_memcpy(arg_out, hdr + p, alen);
            arg_out[alen] = '\0';
            has_arg = true;
        }
    }
    return 1;
}

int validate_elf(int fd, Elf64_Ehdr& ehdr, Elf64_Phdr* phdrs, size_t max_phdrs, LoadedElf& info) {
    rt_memset(&info, 0, sizeof(info));
    if (!pread_exact(fd, &ehdr, sizeof(ehdr), 0)) return -ENOEXEC;
    if (ehdr.e_ident[0] != 0x7F || ehdr.e_ident[1] != 'E' || ehdr.e_ident[2] != 'L' || ehdr.e_ident[3] != 'F') {
        return -ENOEXEC;
    }
    if (ehdr.e_ident[EI_CLASS] != ELFCLASS64 || ehdr.e_ident[EI_DATA] != ELFDATA2LSB) return -ENOEXEC;
    if (ehdr.e_machine != kElfMachine) return -ENOEXEC;
    if (ehdr.e_type != ET_EXEC && ehdr.e_type != ET_DYN) return -ENOEXEC;
    if (ehdr.e_phentsize != sizeof(Elf64_Phdr) || ehdr.e_phnum == 0 || ehdr.e_phnum > max_phdrs) return -ENOEXEC;

    if (!pread_exact(fd, phdrs, ehdr.e_phnum * sizeof(Elf64_Phdr), ehdr.e_phoff)) return -ENOEXEC;

    info.phent = ehdr.e_phentsize;
    info.phnum = ehdr.e_phnum;
    for (uint16_t i = 0; i < ehdr.e_phnum; ++i) {
        if (phdrs[i].p_type == PT_INTERP) {
            if (phdrs[i].p_filesz == 0 || phdrs[i].p_filesz >= sizeof(info.interp)) return -ENOEXEC;
            if (!pread_exact(fd, info.interp, phdrs[i].p_filesz, phdrs[i].p_offset)) return -ENOEXEC;
            info.interp[phdrs[i].p_filesz] = '\0';
            info.has_interp = true;
        }
    }
    return 0;
}

int map_elf_segments(int fd, const Elf64_Ehdr& ehdr, const Elf64_Phdr* phdrs, LoadedElf& info) {
    const uint64_t page = g_state.page_size;
    uint64_t min_v = UINT64_MAX;
    uint64_t max_v = 0;
    bool any_load = false;

    for (uint16_t i = 0; i < ehdr.e_phnum; ++i) {
        const auto& p = phdrs[i];
        if (p.p_type != PT_LOAD) continue;
        any_load = true;
        if ((p.p_vaddr & (page - 1)) != (p.p_offset & (page - 1))) {
            rt_log_line(g_state.log_fd, "[plx] ELF segment not aligned to host page size");
            return -EINVAL;
        }
        uint64_t s = rt_align_down(p.p_vaddr, page);
        uint64_t e = rt_align_up(p.p_vaddr + p.p_memsz, page);
        if (s < min_v) min_v = s;
        if (e > max_v) max_v = e;
    }
    if (!any_load || max_v <= min_v) return -ENOEXEC;

    uint64_t load_bias = 0;
    if (ehdr.e_type == ET_DYN) {
        uint64_t span = max_v - min_v;
        long base = raw_syscall6(__NR_mmap, 0, static_cast<long>(span), PROT_NONE,
                                 MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
        if (base < 0 && base > -4096) return static_cast<int>(base);
        load_bias = static_cast<uint64_t>(base) - min_v;
    }

    uint64_t phdr_addr = 0;
    bool has_pt_phdr = false;
    for (uint16_t i = 0; i < ehdr.e_phnum; ++i) {
        const auto& p = phdrs[i];
        if (p.p_type == PT_PHDR) {
            phdr_addr = load_bias + p.p_vaddr;
            has_pt_phdr = true;
        }
        if (p.p_type != PT_LOAD) continue;

        int prot = 0;
        if (p.p_flags & PF_R) prot |= PROT_READ;
        if (p.p_flags & PF_W) prot |= PROT_WRITE;
        if (p.p_flags & PF_X) prot |= PROT_EXEC;

        uint64_t seg_start = rt_align_down(load_bias + p.p_vaddr, page);
        uint64_t file_off = rt_align_down(p.p_offset, page);
        uint64_t file_end = rt_align_up(load_bias + p.p_vaddr + p.p_filesz, page);
        uint64_t mem_end = rt_align_up(load_bias + p.p_vaddr + p.p_memsz, page);

        if (file_end > seg_start) {
            // Map strictly from O_RDONLY fd with MAP_PRIVATE (permitted by Android SELinux targetSdk=36).
            long m = raw_syscall6(__NR_mmap, static_cast<long>(seg_start),
                                  static_cast<long>(file_end - seg_start),
                                  prot, MAP_PRIVATE | MAP_FIXED, fd, static_cast<long>(file_off));
            if (m < 0 && m > -4096) {
                rt_log_line(g_state.log_fd, "[plx] mmap PT_LOAD failed");
                return static_cast<int>(m);
            }
        }

        if (!has_pt_phdr && ehdr.e_phoff >= p.p_offset && ehdr.e_phoff < p.p_offset + p.p_filesz) {
            phdr_addr = load_bias + p.p_vaddr + (ehdr.e_phoff - p.p_offset);
        }

        if (p.p_memsz > p.p_filesz) {
            uint64_t bss_start = load_bias + p.p_vaddr + p.p_filesz;
            if (file_end > bss_start) {
                if (prot & PROT_WRITE) {
                    rt_memset(reinterpret_cast<void*>(bss_start), 0, file_end - bss_start);
                } else {
                    raw_syscall3(__NR_mprotect, static_cast<long>(seg_start),
                                 static_cast<long>(file_end - seg_start), prot | PROT_WRITE);
                    rt_memset(reinterpret_cast<void*>(bss_start), 0, file_end - bss_start);
                    raw_syscall3(__NR_mprotect, static_cast<long>(seg_start),
                                 static_cast<long>(file_end - seg_start), prot);
                }
            }
            if (mem_end > file_end) {
                long b = raw_syscall6(__NR_mmap, static_cast<long>(file_end),
                                      static_cast<long>(mem_end - file_end),
                                      prot, MAP_PRIVATE | MAP_ANONYMOUS | MAP_FIXED, -1, 0);
                if (b < 0 && b > -4096) return static_cast<int>(b);
            }
        }
    }

    info.load_bias = load_bias;
    info.entry = load_bias + ehdr.e_entry;
    info.phdr_addr = phdr_addr ? phdr_addr : (load_bias + min_v + ehdr.e_phoff);
    return 0;
}

void close_cloexec_fds(int keep1, int keep2, int keep3) {
    long dfd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>("/proc/self/fd"),
                            O_RDONLY | O_DIRECTORY | O_CLOEXEC, 0);
    if (dfd < 0) return;

    uint8_t buf[4096];
    int to_close[512];
    size_t nclose = 0;

    for (;;) {
        long n = raw_syscall3(__NR_getdents64, dfd, reinterpret_cast<long>(buf), sizeof(buf));
        if (n <= 0) break;
        long pos = 0;
        while (pos < n) {
            auto* d = reinterpret_cast<Dirent64*>(buf + pos);
            pos += d->d_reclen;
            if (d->d_name[0] < '0' || d->d_name[0] > '9') continue;
            uint64_t fd_val = 0;
            if (!rt_dec_to_u64(d->d_name, fd_val)) continue;
            int fd = static_cast<int>(fd_val);
            if (fd == static_cast<int>(dfd) || fd == keep1 || fd == keep2 || fd == keep3) continue;
            long flags = raw_syscall3(__NR_fcntl, fd, F_GETFD, 0);
            if (flags >= 0 && (flags & FD_CLOEXEC) && nclose < 512) {
                to_close[nclose++] = fd;
            }
        }
    }
    raw_syscall1(__NR_close, dfd);
    for (size_t i = 0; i < nclose; ++i) {
        raw_syscall1(__NR_close, to_close[i]);
    }
}

void reset_signals_for_exec() {
    for (int sig = 1; sig < 64; ++sig) {
        if (sig == SIGKILL || sig == SIGSTOP || sig == SIGSYS) continue;
        KernelSigaction old{};
        if (raw_syscall4(__NR_rt_sigaction, sig, 0, reinterpret_cast<long>(&old), 8) == 0) {
            if (old.handler != reinterpret_cast<uint64_t>(SIG_DFL) &&
                old.handler != reinterpret_cast<uint64_t>(SIG_IGN)) {
                KernelSigaction dfl{};
                dfl.handler = reinterpret_cast<uint64_t>(SIG_DFL);
                raw_syscall4(__NR_rt_sigaction, sig, reinterpret_cast<long>(&dfl), 0, 8);
            }
        }
    }
}

void unmap_old_guest_vmas(char* maps_buf, size_t maps_cap, uint64_t staging_start, uint64_t staging_end, uint64_t cur_sp) {
    long mfd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>("/proc/self/maps"),
                            O_RDONLY | O_CLOEXEC, 0);
    if (mfd < 0) return;
    size_t len = 0;
    bool ok = read_all_file(static_cast<int>(mfd), maps_buf, maps_cap - 1, len);
    raw_syscall1(__NR_close, mfd);
    if (!ok) return;
    maps_buf[len] = '\0';

    const char* p = maps_buf;
    while (*p) {
        const char* line_end = rt_strchr(p, '\n');
        size_t line_len = line_end ? static_cast<size_t>(line_end - p) : rt_strlen(p);

        uint64_t s = 0, e = 0;
        const char* cur = p;
        if (rt_hex_to_u64(cur, s, &cur) && *cur == '-' && rt_hex_to_u64(cur + 1, e, &cur) && e > s) {
            // Check special kernel mappings in line tail.
            bool special = false;
            for (size_t i = 0; i + 5 < line_len; ++i) {
                if (rt_strncmp(p + i, "[vdso]", 6) == 0 ||
                    rt_strncmp(p + i, "[vvar]", 6) == 0 ||
                    rt_strncmp(p + i, "[vsyscall]", 10) == 0 ||
                    rt_strncmp(p + i, "[vectors]", 9) == 0) {
                    special = true;
                    break;
                }
            }

            // Host libc supplies the SIGSYS restorer for dynamic host builds.
            bool keep = special || overlaps_any(g_state.host_ranges, g_state.host_range_count, s, e);
            if (!keep && overlaps_any(g_state.runtime_ranges, g_state.runtime_range_count, s, e)) keep = true;
            if (!keep && g_state.altstack_base && s < g_state.altstack_base + g_state.altstack_size && e > g_state.altstack_base) keep = true;
            if (!keep && g_state.cmdline_base && s < g_state.cmdline_base + g_state.cmdline_cap && e > g_state.cmdline_base) keep = true;
            if (!keep && g_state.auxv_base && s < g_state.auxv_base + g_state.auxv_cap && e > g_state.auxv_base) keep = true;
            if (!keep && g_state.shm_table && s < reinterpret_cast<uint64_t>(g_state.shm_table) + g_state.shm_table_size &&
                e > reinterpret_cast<uint64_t>(g_state.shm_table)) keep = true;
            if (!keep && s < staging_end && e > staging_start) keep = true;
            if (!keep && cur_sp >= s && cur_sp < e) keep = true;

            if (!keep) {
                raw_syscall2(__NR_munmap, static_cast<long>(s), static_cast<long>(e - s));
            }
        }
        if (!line_end) break;
        p = line_end + 1;
    }
}

uint64_t build_guest_stack(uint64_t stack_top,
                           char* const* argv,
                           size_t argc,
                           char* const* envp,
                           size_t envc,
                           char** arg_ptrs,
                           char** env_ptrs,
                           const char* execfn,
                           const LoadedElf& main_elf,
                           const LoadedElf* interp_elf) {
    uint64_t sp = stack_top;

    // 16 bytes for AT_RANDOM
    sp -= 16;
    uint8_t* rand_ptr = reinterpret_cast<uint8_t*>(sp);
    raw_syscall3(__NR_getrandom, reinterpret_cast<long>(rand_ptr), 16, 0);

    // Copy execfn string
    size_t exlen = rt_strlen(execfn) + 1;
    sp -= exlen;
    char* execfn_ptr = reinterpret_cast<char*>(sp);
    rt_memcpy(execfn_ptr, execfn, exlen);

    // Copy envp strings
    for (size_t i = envc; i > 0; --i) {
        size_t l = rt_strlen(envp[i - 1]) + 1;
        sp -= l;
        rt_memcpy(reinterpret_cast<void*>(sp), envp[i - 1], l);
        env_ptrs[i - 1] = reinterpret_cast<char*>(sp);
    }

    // Copy argv strings
    for (size_t i = argc; i > 0; --i) {
        size_t l = rt_strlen(argv[i - 1]) + 1;
        sp -= l;
        rt_memcpy(reinterpret_cast<void*>(sp), argv[i - 1], l);
        arg_ptrs[i - 1] = reinterpret_cast<char*>(sp);
    }

    sp = rt_align_down(sp, 16);

    struct AuxPair {
        uint64_t type;
        uint64_t val;
    };
    AuxPair aux[kMaxAux];
    size_t auxc = 0;
    auto push_aux = [&](uint64_t t, uint64_t v) {
        if (auxc < kMaxAux) aux[auxc++] = {t, v};
    };

    push_aux(AT_PHDR, main_elf.phdr_addr);
    push_aux(AT_PHENT, main_elf.phent);
    push_aux(AT_PHNUM, main_elf.phnum);
    push_aux(AT_PAGESZ, g_state.page_size);
    push_aux(AT_BASE, interp_elf ? interp_elf->load_bias : 0);
    push_aux(AT_FLAGS, 0);
    push_aux(AT_ENTRY, main_elf.entry);
    push_aux(AT_UID, g_state.fakeroot ? g_state.vuid : static_cast<uint64_t>(raw_syscall0(__NR_getuid)));
    push_aux(AT_EUID, g_state.fakeroot ? g_state.veuid : static_cast<uint64_t>(raw_syscall0(__NR_geteuid)));
    push_aux(AT_GID, g_state.fakeroot ? g_state.vgid : static_cast<uint64_t>(raw_syscall0(__NR_getgid)));
    push_aux(AT_EGID, g_state.fakeroot ? g_state.vegid : static_cast<uint64_t>(raw_syscall0(__NR_getegid)));
    push_aux(AT_SECURE, 0);
    push_aux(AT_CLKTCK, g_state.clktck ? g_state.clktck : 100);
    push_aux(AT_HWCAP, g_state.hwcap);
    push_aux(AT_HWCAP2, g_state.hwcap2);
    if (g_state.vdso_addr) push_aux(AT_SYSINFO_EHDR, g_state.vdso_addr);
    push_aux(AT_RANDOM, reinterpret_cast<uint64_t>(rand_ptr));
    push_aux(AT_EXECFN, reinterpret_cast<uint64_t>(execfn_ptr));
    push_aux(AT_NULL, 0);

    size_t words = 1 + argc + 1 + envc + 1 + auxc * 2;
    if (words & 1) sp -= 8;  // Ensure 16-byte alignment at final sp (pointing to argc).
    sp -= words * sizeof(uint64_t);

    uint64_t* w = reinterpret_cast<uint64_t*>(sp);
    *w++ = argc;
    for (size_t i = 0; i < argc; ++i) *w++ = reinterpret_cast<uint64_t>(arg_ptrs[i]);
    *w++ = 0;
    for (size_t i = 0; i < envc; ++i) *w++ = reinterpret_cast<uint64_t>(env_ptrs[i]);
    *w++ = 0;
    for (size_t i = 0; i < auxc; ++i) {
        *w++ = aux[i].type;
        *w++ = aux[i].val;
    }
    return sp;
}

}  // namespace

void capture_host_ranges() {
    g_state.host_range_count = 0;
    g_state.runtime_range_count = 0;

    char self_exe[kMaxPath];
    long elen = raw_syscall4(__NR_readlinkat, AT_FDCWD, reinterpret_cast<long>("/proc/self/exe"),
                             reinterpret_cast<long>(self_exe), sizeof(self_exe) - 1);
    if (elen > 0) self_exe[elen] = '\0';
    else self_exe[0] = '\0';
    rt_str_copy(g_state.runtime_exe, sizeof(g_state.runtime_exe), self_exe);

    long mfd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>("/proc/self/maps"),
                            O_RDONLY | O_CLOEXEC, 0);
    if (mfd < 0) return;

    char buf[65536];
    size_t len = 0;
    if (!read_all_file(static_cast<int>(mfd), buf, sizeof(buf) - 1, len)) {
        raw_syscall1(__NR_close, mfd);
        return;
    }
    raw_syscall1(__NR_close, mfd);
    buf[len] = '\0';

    uint64_t last_self_end = 0;
    const char* p = buf;
    while (*p) {
        const char* line_end = rt_strchr(p, '\n');
        size_t line_len = line_end ? static_cast<size_t>(line_end - p) : rt_strlen(p);

        uint64_t s = 0, e = 0;
        const char* cur = p;
        if (rt_hex_to_u64(cur, s, &cur) && *cur == '-' && rt_hex_to_u64(cur + 1, e, &cur) && e > s) {
            while (*cur == ' ') ++cur;
            char perms[5] = {};
            for (int i = 0; i < 4 && cur[i]; ++i) perms[i] = cur[i];

            if (perms[2] == 'x' && g_state.host_range_count < kMaxRanges) {
                g_state.host_ranges[g_state.host_range_count++] = {s, e};
            }

            bool is_self = false;
            if (self_exe[0]) {
                size_t sl = rt_strlen(self_exe);
                for (size_t i = 0; i + sl <= line_len; ++i) {
                    if (rt_strncmp(p + i, self_exe, sl) == 0 &&
                        (i + sl == line_len || p[i + sl] == '\n' || p[i + sl] == '\r')) {
                        is_self = true;
                        break;
                    }
                }
            }
            // Protect our static binary's contiguous anonymous BSS immediately following data segment.
            bool is_bss = (last_self_end != 0 && s == last_self_end);
            if (is_bss) {
                // Only treat anonymous mappings (no '/' in line) as BSS.
                bool has_slash = false;
                for (size_t i = 0; i < line_len; ++i) {
                    if (p[i] == '/') { has_slash = true; break; }
                }
                if (has_slash) is_bss = false;
            }
            // Also protect static runtime window anchored at 0x1F00000000..0x1F40000000.
            bool in_fixed = (s >= 0x1F00000000ull && e <= 0x1F40000000ull);
            // Make sure g_state itself is always inside runtime_ranges.
            uint64_t self_addr = reinterpret_cast<uint64_t>(&g_state);
            bool has_state = (self_addr >= s && self_addr < e);

            if ((is_self || is_bss || in_fixed || has_state) && g_state.runtime_range_count < kMaxRanges) {
                g_state.runtime_ranges[g_state.runtime_range_count++] = {s, e};
                last_self_end = e;
            } else {
                last_self_end = 0;
            }
        }
        if (!line_end) break;
        p = line_end + 1;
    }
}

int load_and_exec(int dirfd,
                  const char* guest_path,
                  const char* const* argv,
                  const char* const* envp,
                  int execveat_flags,
                  ucontext_t* uc,
                  GuestEntry* out_entry) {
    if (!guest_path && !(execveat_flags & AT_EMPTY_PATH)) return -EFAULT;

    long staging_raw = raw_syscall6(__NR_mmap, 0, kStagingSize, PROT_READ | PROT_WRITE,
                                    MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (staging_raw < 0 && staging_raw > -4096) return static_cast<int>(staging_raw);
    uint64_t staging_base = static_cast<uint64_t>(staging_raw);
    uint64_t staging_end = staging_base + kStagingSize;

    auto cleanup_staging = [&]() {
        raw_syscall2(__NR_munmap, static_cast<long>(staging_base), kStagingSize);
    };

    auto* sc = reinterpret_cast<ExecScratch*>(staging_base);
    size_t used = 0;

    auto copy_str = [&](const char* s) -> char* {
        size_t l = rt_strlen(s) + 1;
        if (used + l > kArgsAreaSize) return nullptr;
        char* dst = sc->args_area + used;
        rt_memcpy(dst, s, l);
        used += l;
        return dst;
    };

    size_t argc = 0;
    if (argv) {
        while (argv[argc] && argc < kMaxArgs - 8) {
            sc->arg_list[argc] = copy_str(argv[argc]);
            if (!sc->arg_list[argc]) { cleanup_staging(); return -E2BIG; }
            ++argc;
        }
    }
    size_t envc = 0;
    if (envp) {
        while (envp[envc]) {
            if (envc == kMaxEnvs - 1) { cleanup_staging(); return -E2BIG; }
            sc->env_list[envc] = copy_str(envp[envc]);
            if (!sc->env_list[envc]) { cleanup_staging(); return -E2BIG; }
            ++envc;
        }
    }

    if (execveat_flags & AT_EMPTY_PATH) {
        char fdlink[64], num[24];
        rt_u64_to_dec(static_cast<uint64_t>(dirfd), num, sizeof(num));
        fdlink[0] = '\0';
        rt_str_append(fdlink, sizeof(fdlink), "/proc/self/fd/");
        rt_str_append(fdlink, sizeof(fdlink), num);
        long lr = raw_syscall4(__NR_readlinkat, AT_FDCWD, reinterpret_cast<long>(fdlink),
                               reinterpret_cast<long>(sc->host_tmp), sizeof(sc->host_tmp) - 1);
        if (lr <= 0) { cleanup_staging(); return -ENOENT; }
        sc->host_tmp[lr] = '\0';
        if (host_to_guest_path(sc->host_tmp, sc->cur_guest, sizeof(sc->cur_guest)) < 0) {
            rt_str_copy(sc->cur_guest, sizeof(sc->cur_guest), sc->host_tmp);
        }
    } else {
        if (!rt_str_copy(sc->cur_guest, sizeof(sc->cur_guest), guest_path)) {
            cleanup_staging();
            return -ENAMETOOLONG;
        }
    }

    int main_fd = -1;
    bool follow = (execveat_flags & AT_SYMLINK_NOFOLLOW) == 0;

    for (int depth = 0; depth <= kMaxShebangDepth; ++depth) {
        int rc = resolve_path(depth == 0 ? dirfd : AT_FDCWD, sc->cur_guest,
                              sc->main_host, sizeof(sc->main_host), follow, nullptr,
                              sc->main_vpath, sizeof(sc->main_vpath));
        if (rc < 0) { cleanup_staging(); return rc; }

        long fd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>(sc->main_host), O_RDONLY | O_CLOEXEC, 0);
        if (fd < 0) { cleanup_staging(); return static_cast<int>(fd); }

        uint8_t hdr[256];
        long nr = raw_syscall4(__NR_pread64, fd, reinterpret_cast<long>(hdr), sizeof(hdr), 0);
        if (nr < 0) {
            raw_syscall1(__NR_close, fd);
            cleanup_staging();
            return static_cast<int>(nr);
        }

        bool has_arg = false;
        int sb = parse_shebang(hdr, static_cast<size_t>(nr), sc->interp, sizeof(sc->interp),
                               sc->shebang_arg, sizeof(sc->shebang_arg), has_arg);
        if (sb < 0) {
            raw_syscall1(__NR_close, fd);
            cleanup_staging();
            return sb;
        }
        if (sb == 0) {
            main_fd = static_cast<int>(fd);
            break;
        }

        raw_syscall1(__NR_close, fd);
        if (depth == kMaxShebangDepth) { cleanup_staging(); return -ELOOP; }

        size_t insert = has_arg ? 2 : 1;
        size_t shift = (argc > 0) ? insert : (insert + 1);
        if (argc + shift >= kMaxArgs) { cleanup_staging(); return -E2BIG; }
        char* s_interp = copy_str(sc->interp);
        char* s_arg = has_arg ? copy_str(sc->shebang_arg) : nullptr;
        char* s_script = copy_str(sc->main_vpath);
        if (!s_interp || (has_arg && !s_arg) || !s_script) { cleanup_staging(); return -E2BIG; }

        if (argc == 0) {
            sc->arg_list[0] = s_interp;
            size_t k = 1;
            if (has_arg) sc->arg_list[k++] = s_arg;
            sc->arg_list[k++] = s_script;
            argc = k;
        } else {
            for (size_t i = argc; i > 1; --i) sc->arg_list[i - 1 + insert] = sc->arg_list[i - 1];
            sc->arg_list[0] = s_interp;
            if (has_arg) {
                sc->arg_list[1] = s_arg;
                sc->arg_list[2] = s_script;
            } else {
                sc->arg_list[1] = s_script;
            }
            argc += insert;
        }
        if (!rt_str_copy(sc->cur_guest, sizeof(sc->cur_guest), sc->interp)) {
            cleanup_staging();
            return -ENAMETOOLONG;
        }
        follow = true;
    }

    if (main_fd < 0) { cleanup_staging(); return -ENOEXEC; }

    int vrc = validate_elf(main_fd, sc->main_ehdr, sc->main_phdrs, kMaxPhdrs, sc->main_elf);
    if (vrc < 0) {
        raw_syscall1(__NR_close, main_fd);
        cleanup_staging();
        return vrc;
    }

    int interp_fd = -1;
    if (sc->main_elf.has_interp) {
        int rc = resolve_path(AT_FDCWD, sc->main_elf.interp, sc->interp_host, sizeof(sc->interp_host), true);
        if (rc < 0) {
            raw_syscall1(__NR_close, main_fd);
            cleanup_staging();
            return rc;
        }
        long fd = raw_syscall4(__NR_openat, AT_FDCWD, reinterpret_cast<long>(sc->interp_host), O_RDONLY | O_CLOEXEC, 0);
        if (fd < 0) {
            raw_syscall1(__NR_close, main_fd);
            cleanup_staging();
            return static_cast<int>(fd);
        }
        interp_fd = static_cast<int>(fd);
        vrc = validate_elf(interp_fd, sc->interp_ehdr, sc->interp_phdrs, kMaxPhdrs, sc->interp_elf);
        if (vrc < 0) {
            raw_syscall1(__NR_close, interp_fd);
            raw_syscall1(__NR_close, main_fd);
            cleanup_staging();
            return vrc;
        }
    }

    // Point of no return when replacing an existing guest image (uc != nullptr).
    if (uc != nullptr) {
        close_cloexec_fds(main_fd, interp_fd, g_state.log_fd);
        disable_guest_altstack();
        reset_signals_for_exec();
        uint64_t cur_sp = reinterpret_cast<uint64_t>(&main_fd);
        unmap_old_guest_vmas(sc->maps_buf, kMapsBufSize, staging_base, staging_end, cur_sp);
    }

    int mrc = map_elf_segments(main_fd, sc->main_ehdr, sc->main_phdrs, sc->main_elf);
    raw_syscall1(__NR_close, main_fd);
    if (mrc < 0) {
        if (interp_fd >= 0) raw_syscall1(__NR_close, interp_fd);
        cleanup_staging();
        return mrc;
    }

    if (interp_fd >= 0) {
        mrc = map_elf_segments(interp_fd, sc->interp_ehdr, sc->interp_phdrs, sc->interp_elf);
        raw_syscall1(__NR_close, interp_fd);
        if (mrc < 0) {
            cleanup_staging();
            return mrc;
        }
    }

    // Allocate fresh 8 MB guest stack + 1 guard page below it.
    uint64_t page = g_state.page_size;
    uint64_t total_stack = kGuestStackSize + page;
    long stk = raw_syscall6(__NR_mmap, 0, static_cast<long>(total_stack), PROT_READ | PROT_WRITE,
                            MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (stk < 0 && stk > -4096) {
        cleanup_staging();
        return static_cast<int>(stk);
    }
    raw_syscall3(__NR_mprotect, stk, static_cast<long>(page), PROT_NONE);
    uint64_t stack_top = static_cast<uint64_t>(stk) + total_stack;

    if (argc == 0) {
        sc->arg_list[0] = copy_str(sc->main_vpath);
        argc = 1;
    }
    uint64_t new_sp = build_guest_stack(stack_top, sc->arg_list, argc, sc->env_list, envc,
                                        sc->arg_ptrs, sc->env_ptrs, sc->main_vpath,
                                        sc->main_elf, sc->main_elf.has_interp ? &sc->interp_elf : nullptr);
    save_guest_cmdline(sc->arg_list, argc);
    save_guest_auxv(new_sp);
    uint64_t entry_pc = sc->main_elf.has_interp ? sc->interp_elf.entry : sc->main_elf.entry;

    // Update virtual /proc/self/exe and thread/process comm name.
    rt_str_copy(g_state.exe_vpath, sizeof(g_state.exe_vpath), sc->main_vpath);
    const char* base = rt_strrchr(sc->main_vpath, '/');
    base = base ? (base + 1) : sc->main_vpath;
    raw_syscall2(__NR_prctl, PR_SET_NAME, reinterpret_cast<long>(base));

    cleanup_staging();

    if (uc) {
        uc_prepare_exec(uc, new_sp, entry_pc);
    }
    if (out_entry) {
        out_entry->sp = new_sp;
        out_entry->pc = entry_pc;
    }
    return 0;
}

void save_guest_cmdline(char* const* argv, size_t argc) {
    size_t need = 1;
    for (size_t i = 0; i < argc; ++i) {
        need += rt_strlen(argv[i]) + 1;
    }
    uint64_t page = g_state.page_size ? g_state.page_size : 4096;
    uint64_t cap = (need + page - 1) & ~(page - 1);
    if (cap < page) cap = page;
    long mapped = raw_syscall6(__NR_mmap, 0, static_cast<long>(cap), PROT_READ | PROT_WRITE,
                               MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (mapped < 0 && mapped > -4096) return;
    auto* dst = reinterpret_cast<char*>(mapped);
    size_t off = 0;
    for (size_t i = 0; i < argc; ++i) {
        size_t n = rt_strlen(argv[i]);
        rt_memcpy(dst + off, argv[i], n);
        off += n;
        dst[off++] = '\0';
    }
    if (off == 0) dst[off++] = '\0';
    uint64_t old = g_state.cmdline_base;
    uint64_t old_cap = g_state.cmdline_cap;
    g_state.cmdline_base = static_cast<uint64_t>(mapped);
    g_state.cmdline_cap = cap;
    g_state.cmdline_len = off;
    if (old) raw_syscall2(__NR_munmap, static_cast<long>(old), static_cast<long>(old_cap));
}

void save_guest_auxv(uint64_t sp) {
    auto* w = reinterpret_cast<uint64_t*>(sp);
    size_t argc = static_cast<size_t>(w[0]);
    size_t i = 1 + argc + 1;
    while (w[i]) ++i;
    ++i;
    size_t start = i;
    while (w[i] != 0 && i - start < 128) i += 2;
    i += 2;
    size_t bytes = (i - start) * sizeof(uint64_t);
    uint64_t page = g_state.page_size ? g_state.page_size : 4096;
    uint64_t cap = (bytes + page - 1) & ~(page - 1);
    if (cap < page) cap = page;
    long mapped = raw_syscall6(__NR_mmap, 0, static_cast<long>(cap), PROT_READ | PROT_WRITE,
                               MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    if (mapped < 0 && mapped > -4096) return;
    rt_memcpy(reinterpret_cast<void*>(mapped), w + start, bytes);
    uint64_t old = g_state.auxv_base;
    uint64_t old_cap = g_state.auxv_cap;
    g_state.auxv_base = static_cast<uint64_t>(mapped);
    g_state.auxv_cap = cap;
    g_state.auxv_len = bytes;
    if (old) raw_syscall2(__NR_munmap, static_cast<long>(old), static_cast<long>(old_cap));
}

void disable_guest_altstack() {
    stack_t off{};
    off.ss_flags = SS_DISABLE;
    raw_syscall2(__NR_sigaltstack, reinterpret_cast<long>(&off), 0);
    reset_altstack_views();
}

}  // namespace plx
