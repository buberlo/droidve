#pragma once

#include <asm/unistd.h>
#include <linux/audit.h>
#include <elf.h>
#include <stddef.h>
#include <stdint.h>
#include <sys/syscall.h>
#include <ucontext.h>

namespace plx {

#if defined(__aarch64__)
constexpr uint32_t kAuditArch = AUDIT_ARCH_AARCH64;
constexpr uint16_t kElfMachine = EM_AARCH64;
constexpr const char* kArchName = "aarch64";

__attribute__((noinline)) inline long raw_syscall0(long nr) {
    register long x8 __asm__("x8") = nr;
    register long x0 __asm__("x0");
    __asm__ volatile("svc #0" : "=r"(x0) : "r"(x8) : "memory", "cc");
    return x0;
}

__attribute__((noinline)) inline long raw_syscall1(long nr, long a0) {
    register long x8 __asm__("x8") = nr;
    register long x0 __asm__("x0") = a0;
    __asm__ volatile("svc #0" : "+r"(x0) : "r"(x8) : "memory", "cc");
    return x0;
}

__attribute__((noinline)) inline long raw_syscall2(long nr, long a0, long a1) {
    register long x8 __asm__("x8") = nr;
    register long x0 __asm__("x0") = a0;
    register long x1 __asm__("x1") = a1;
    __asm__ volatile("svc #0" : "+r"(x0) : "r"(x8), "r"(x1) : "memory", "cc");
    return x0;
}

__attribute__((noinline)) inline long raw_syscall3(long nr, long a0, long a1, long a2) {
    register long x8 __asm__("x8") = nr;
    register long x0 __asm__("x0") = a0;
    register long x1 __asm__("x1") = a1;
    register long x2 __asm__("x2") = a2;
    __asm__ volatile("svc #0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2) : "memory", "cc");
    return x0;
}

__attribute__((noinline)) inline long raw_syscall4(long nr, long a0, long a1, long a2, long a3) {
    register long x8 __asm__("x8") = nr;
    register long x0 __asm__("x0") = a0;
    register long x1 __asm__("x1") = a1;
    register long x2 __asm__("x2") = a2;
    register long x3 __asm__("x3") = a3;
    __asm__ volatile("svc #0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2), "r"(x3) : "memory", "cc");
    return x0;
}

__attribute__((noinline)) inline long raw_syscall5(long nr, long a0, long a1, long a2, long a3, long a4) {
    register long x8 __asm__("x8") = nr;
    register long x0 __asm__("x0") = a0;
    register long x1 __asm__("x1") = a1;
    register long x2 __asm__("x2") = a2;
    register long x3 __asm__("x3") = a3;
    register long x4 __asm__("x4") = a4;
    __asm__ volatile("svc #0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2), "r"(x3), "r"(x4) : "memory", "cc");
    return x0;
}

__attribute__((noinline)) inline long raw_syscall6(long nr, long a0, long a1, long a2, long a3, long a4, long a5) {
    register long x8 __asm__("x8") = nr;
    register long x0 __asm__("x0") = a0;
    register long x1 __asm__("x1") = a1;
    register long x2 __asm__("x2") = a2;
    register long x3 __asm__("x3") = a3;
    register long x4 __asm__("x4") = a4;
    register long x5 __asm__("x5") = a5;
    __asm__ volatile("svc #0" : "+r"(x0) : "r"(x8), "r"(x1), "r"(x2), "r"(x3), "r"(x4), "r"(x5) : "memory", "cc");
    return x0;
}

inline long uc_nr(const ucontext_t* uc) { return static_cast<long>(uc->uc_mcontext.regs[8]); }
inline long uc_arg(const ucontext_t* uc, int i) { return static_cast<long>(uc->uc_mcontext.regs[i]); }
inline void uc_set_ret(ucontext_t* uc, long v) { uc->uc_mcontext.regs[0] = static_cast<uint64_t>(v); }
inline uint64_t uc_sp(const ucontext_t* uc) { return static_cast<uint64_t>(uc->uc_mcontext.sp); }
inline void uc_set_sp(ucontext_t* uc, uint64_t sp) { uc->uc_mcontext.sp = sp; }
inline uint64_t uc_pc(const ucontext_t* uc) { return static_cast<uint64_t>(uc->uc_mcontext.pc); }

inline void uc_prepare_exec(ucontext_t* uc, uint64_t new_sp, uint64_t entry_pc) {
    for (int i = 0; i < 31; ++i) uc->uc_mcontext.regs[i] = 0;
    uc->uc_mcontext.pstate = 0;
    uc->uc_mcontext.sp = new_sp;
    uc->uc_mcontext.pc = entry_pc;
    // Clear guest/host TLS register before returning into ld-linux-aarch64.so.1.
    __asm__ volatile("msr tpidr_el0, xzr" ::: "memory");
}

[[noreturn]] inline void plx_jump_to_guest(uint64_t sp, uint64_t pc) {
    register uint64_t x0 __asm__("x0") = sp;
    register uint64_t x1 __asm__("x1") = pc;
    __asm__ volatile(
        "mov sp, x0\n"
        "mov x16, x1\n"
        "msr tpidr_el0, xzr\n"
        "mov x0, xzr\n"
        "mov x1, xzr\n"
        "mov x2, xzr\n"
        "mov x3, xzr\n"
        "mov x4, xzr\n"
        "mov x5, xzr\n"
        "mov x6, xzr\n"
        "mov x7, xzr\n"
        "mov x8, xzr\n"
        "mov x9, xzr\n"
        "mov x10, xzr\n"
        "mov x11, xzr\n"
        "mov x12, xzr\n"
        "mov x13, xzr\n"
        "mov x14, xzr\n"
        "mov x15, xzr\n"
        "mov x17, xzr\n"
        "mov x18, xzr\n"
        "mov x19, xzr\n"
        "mov x20, xzr\n"
        "mov x21, xzr\n"
        "mov x22, xzr\n"
        "mov x23, xzr\n"
        "mov x24, xzr\n"
        "mov x25, xzr\n"
        "mov x26, xzr\n"
        "mov x27, xzr\n"
        "mov x28, xzr\n"
        "mov x29, xzr\n"
        "mov x30, xzr\n"
        "br x16\n"
        :
        : "r"(x0), "r"(x1)
        : "memory");
    __builtin_unreachable();
}

// Kernel struct stat layout on Linux aarch64 (asm-generic/stat.h).
struct KernelStat {
    uint64_t st_dev;
    uint64_t st_ino;
    uint32_t st_mode;
    uint32_t st_nlink;
    uint32_t st_uid;
    uint32_t st_gid;
    uint64_t st_rdev;
    uint64_t __pad1;
    int64_t st_size;
    int32_t st_blksize;
    int32_t __pad2;
    int64_t st_blocks;
    int64_t k_atime_sec;
    int64_t k_atime_nsec;
    int64_t k_mtime_sec;
    int64_t k_mtime_nsec;
    int64_t k_ctime_sec;
    int64_t k_ctime_nsec;
    uint32_t __unused4;
    uint32_t __unused5;
};
static_assert(offsetof(KernelStat, st_mode) == 16);
static_assert(offsetof(KernelStat, st_uid) == 24);
static_assert(offsetof(KernelStat, st_gid) == 28);

#elif defined(__x86_64__)
constexpr uint32_t kAuditArch = AUDIT_ARCH_X86_64;
constexpr uint16_t kElfMachine = EM_X86_64;
constexpr const char* kArchName = "x86_64";
constexpr long kArchSetFs = 0x1002;

__attribute__((noinline)) inline long raw_syscall0(long nr) {
    long ret;
    __asm__ volatile("syscall" : "=a"(ret) : "a"(nr) : "rcx", "r11", "memory", "cc");
    return ret;
}

__attribute__((noinline)) inline long raw_syscall1(long nr, long a0) {
    long ret;
    __asm__ volatile("syscall" : "=a"(ret) : "a"(nr), "D"(a0) : "rcx", "r11", "memory", "cc");
    return ret;
}

__attribute__((noinline)) inline long raw_syscall2(long nr, long a0, long a1) {
    long ret;
    __asm__ volatile("syscall" : "=a"(ret) : "a"(nr), "D"(a0), "S"(a1) : "rcx", "r11", "memory", "cc");
    return ret;
}

__attribute__((noinline)) inline long raw_syscall3(long nr, long a0, long a1, long a2) {
    long ret;
    __asm__ volatile("syscall" : "=a"(ret) : "a"(nr), "D"(a0), "S"(a1), "d"(a2) : "rcx", "r11", "memory", "cc");
    return ret;
}

__attribute__((noinline)) inline long raw_syscall4(long nr, long a0, long a1, long a2, long a3) {
    long ret;
    register long r10 __asm__("r10") = a3;
    __asm__ volatile("syscall" : "=a"(ret) : "a"(nr), "D"(a0), "S"(a1), "d"(a2), "r"(r10) : "rcx", "r11", "memory", "cc");
    return ret;
}

__attribute__((noinline)) inline long raw_syscall5(long nr, long a0, long a1, long a2, long a3, long a4) {
    long ret;
    register long r10 __asm__("r10") = a3;
    register long r8 __asm__("r8") = a4;
    __asm__ volatile("syscall" : "=a"(ret) : "a"(nr), "D"(a0), "S"(a1), "d"(a2), "r"(r10), "r"(r8) : "rcx", "r11", "memory", "cc");
    return ret;
}

__attribute__((noinline)) inline long raw_syscall6(long nr, long a0, long a1, long a2, long a3, long a4, long a5) {
    long ret;
    register long r10 __asm__("r10") = a3;
    register long r8 __asm__("r8") = a4;
    register long r9 __asm__("r9") = a5;
    __asm__ volatile("syscall" : "=a"(ret) : "a"(nr), "D"(a0), "S"(a1), "d"(a2), "r"(r10), "r"(r8), "r"(r9) : "rcx", "r11", "memory", "cc");
    return ret;
}

inline long uc_nr(const ucontext_t* uc) { return static_cast<long>(uc->uc_mcontext.gregs[REG_RAX]); }
inline long uc_arg(const ucontext_t* uc, int i) {
    switch (i) {
        case 0: return static_cast<long>(uc->uc_mcontext.gregs[REG_RDI]);
        case 1: return static_cast<long>(uc->uc_mcontext.gregs[REG_RSI]);
        case 2: return static_cast<long>(uc->uc_mcontext.gregs[REG_RDX]);
        case 3: return static_cast<long>(uc->uc_mcontext.gregs[REG_R10]);
        case 4: return static_cast<long>(uc->uc_mcontext.gregs[REG_R8]);
        case 5: return static_cast<long>(uc->uc_mcontext.gregs[REG_R9]);
        default: return 0;
    }
}
inline void uc_set_ret(ucontext_t* uc, long v) { uc->uc_mcontext.gregs[REG_RAX] = static_cast<greg_t>(v); }
inline uint64_t uc_sp(const ucontext_t* uc) { return static_cast<uint64_t>(uc->uc_mcontext.gregs[REG_RSP]); }
inline void uc_set_sp(ucontext_t* uc, uint64_t sp) { uc->uc_mcontext.gregs[REG_RSP] = static_cast<greg_t>(sp); }
inline uint64_t uc_pc(const ucontext_t* uc) { return static_cast<uint64_t>(uc->uc_mcontext.gregs[REG_RIP]); }

inline void uc_prepare_exec(ucontext_t* uc, uint64_t new_sp, uint64_t entry_pc) {
    const greg_t csgsfs = uc->uc_mcontext.gregs[REG_CSGSFS];
    for (int i = 0; i < NGREG; ++i) uc->uc_mcontext.gregs[i] = 0;
    uc->uc_mcontext.gregs[REG_CSGSFS] = csgsfs;
    uc->uc_mcontext.gregs[REG_RSP] = static_cast<greg_t>(new_sp);
    uc->uc_mcontext.gregs[REG_RIP] = static_cast<greg_t>(entry_pc);
    uc->uc_mcontext.gregs[REG_EFL] = 0x202;
    raw_syscall2(__NR_arch_prctl, kArchSetFs, 0);
}

[[noreturn]] inline void plx_jump_to_guest(uint64_t sp, uint64_t pc) {
    raw_syscall2(__NR_arch_prctl, kArchSetFs, 0);
    __asm__ volatile(
        "mov %0, %%rsp\n"
        "mov %1, %%r11\n"
        "xor %%rax, %%rax\n"
        "xor %%rbx, %%rbx\n"
        "xor %%rcx, %%rcx\n"
        "xor %%rdx, %%rdx\n"
        "xor %%rsi, %%rsi\n"
        "xor %%rdi, %%rdi\n"
        "xor %%rbp, %%rbp\n"
        "xor %%r8, %%r8\n"
        "xor %%r9, %%r9\n"
        "xor %%r10, %%r10\n"
        "xor %%r12, %%r12\n"
        "xor %%r13, %%r13\n"
        "xor %%r14, %%r14\n"
        "xor %%r15, %%r15\n"
        "jmp *%%r11\n"
        :
        : "r"(sp), "r"(pc)
        : "memory");
    __builtin_unreachable();
}

// Kernel struct stat layout on Linux x86_64.
struct KernelStat {
    uint64_t st_dev;
    uint64_t st_ino;
    uint64_t st_nlink;
    uint32_t st_mode;
    uint32_t st_uid;
    uint32_t st_gid;
    uint32_t __pad0;
    uint64_t st_rdev;
    int64_t st_size;
    int64_t st_blksize;
    int64_t st_blocks;
    int64_t k_atime_sec;
    int64_t k_atime_nsec;
    int64_t k_mtime_sec;
    int64_t k_mtime_nsec;
    int64_t k_ctime_sec;
    int64_t k_ctime_nsec;
    int64_t __unused[3];
};
static_assert(offsetof(KernelStat, st_mode) == 24);
static_assert(offsetof(KernelStat, st_uid) == 28);
static_assert(offsetof(KernelStat, st_gid) == 32);

#else
#error "Unsupported architecture"
#endif

// Kernel statx layout (uniform across aarch64 and x86_64).
struct KernelStatxTimestamp {
    int64_t tv_sec;
    uint32_t tv_nsec;
    int32_t __reserved;
};

struct KernelStatx {
    uint32_t stx_mask;
    uint32_t stx_blksize;
    uint64_t stx_attributes;
    uint32_t stx_nlink;
    uint32_t stx_uid;
    uint32_t stx_gid;
    uint16_t stx_mode;
    uint16_t __spare0[1];
    uint64_t stx_ino;
    uint64_t stx_size;
    uint64_t stx_blocks;
    uint64_t stx_attributes_mask;
    KernelStatxTimestamp stx_atime;
    KernelStatxTimestamp stx_btime;
    KernelStatxTimestamp stx_ctime;
    KernelStatxTimestamp stx_mtime;
    uint32_t stx_rdev_major;
    uint32_t stx_rdev_minor;
    uint32_t stx_dev_major;
    uint32_t stx_dev_minor;
    uint64_t stx_mnt_id;
    uint32_t stx_dio_mem_align;
    uint32_t stx_dio_offset_align;
    uint64_t __spare3[12];
};
static_assert(offsetof(KernelStatx, stx_uid) == 20);
static_assert(offsetof(KernelStatx, stx_gid) == 24);
static_assert(offsetof(KernelStatx, stx_mode) == 28);

}  // namespace plx
