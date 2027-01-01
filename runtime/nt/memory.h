#pragma once
#include "executive.h"
#include <cstddef>
#include <map>
#include <mutex>
#include <vector>

namespace dve::nt {
constexpr uint32_t Commit = 0x1000, Reserve = 0x2000, Decommit = 0x4000, Release = 0x8000;
constexpr uint32_t NoAccess = 1, ReadOnly = 2, ReadWrite = 4;
constexpr Status NotCommitted = 0xc000002d, MemoryNotAllocated = 0xc00000a0;
struct MemoryInfo {
    void *allocationBase, *base;
    size_t size;
    uint32_t state, protection;
};

// Owns only anonymous data mappings allocated here. Host page size is used.
// Callers synchronize direct memory accesses against protection and release.
class AddressSpace {
    struct Region {
        std::vector<uint8_t> pages; // zero denotes reserved, otherwise protection
    };
    using Table = std::map<uintptr_t,Region>;
    Table regions;
    std::mutex lock;
    size_t reserved = 0;
    Table::iterator find(uintptr_t address);
    Status change(void **address, size_t *size, uint32_t protection, uint32_t *old);
public:
    const size_t pageSize;
    AddressSpace();
    ~AddressSpace();
    Status NtAllocateVirtualMemory(void **address, size_t *size, uint32_t flags, uint32_t protection);
    Status NtProtectVirtualMemory(void **address, size_t *size, uint32_t protection, uint32_t *old);
    Status NtFreeVirtualMemory(void **address, size_t *size, uint32_t flags);
    Status NtQueryVirtualMemory(const void *address, MemoryInfo *out);
};
}
