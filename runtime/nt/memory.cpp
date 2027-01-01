#include "memory.h"
#include <algorithm>
#include <sys/mman.h>
#include <unistd.h>

namespace dve::nt {
namespace {
constexpr size_t granularity = 65536, maxReserved = 256 << 20;
int nativeProtection(uint32_t p) {
    switch (p) {
        case ReadWrite: return PROT_READ | PROT_WRITE;
        case ReadOnly: return PROT_READ;
        case NoAccess: return PROT_NONE;
        default: return -1;
    }
}
}
AddressSpace::AddressSpace() : pageSize(getpagesize()) {}
AddressSpace::~AddressSpace() {
    for (auto &[base, region] : regions)
        munmap(reinterpret_cast<void *>(base),region.pages.size()*pageSize);
}
AddressSpace::Table::iterator AddressSpace::find(uintptr_t address) {
    auto it = regions.upper_bound(address);
    if (it == regions.begin()) return regions.end();
    --it;
    return (address-it->first)/pageSize < it->second.pages.size() ? it : regions.end();
}

Status AddressSpace::NtAllocateVirtualMemory(void **address, size_t *size, uint32_t flags, uint32_t p) {
    if (!address || !size || !*size) return InvalidParameter;
    if (nativeProtection(p)<0) return NotSupported;
    std::lock_guard guard(lock);
    if (flags == Commit && *address) return change(address,size,p,nullptr);
    if (*address || (flags!=Reserve && flags!=Commit && flags!=(Reserve|Commit))) return NotSupported;
    if (*size > maxReserved-reserved || pageSize>granularity) return NoMemory;
    size_t length = (*size+pageSize-1)/pageSize*pageSize;
    bool commit = flags & Commit;
    auto raw = mmap(nullptr,length+granularity,commit ? nativeProtection(p) : PROT_NONE,
                    MAP_PRIVATE|MAP_ANONYMOUS,-1,0);
    if (raw==MAP_FAILED) return NoMemory;
    auto start = reinterpret_cast<uintptr_t>(raw);
    auto base = (start+granularity-1)&~(granularity-1);
    if (base!=start) munmap(raw,base-start);
    munmap(reinterpret_cast<void *>(base+length),granularity-(base-start));
    try {
        regions.emplace(base,Region{std::vector<uint8_t>(length/pageSize,commit ? p : 0)});
    } catch (const std::bad_alloc &) {
        munmap(reinterpret_cast<void *>(base),length);
        return NoMemory;
    }
    reserved += length;
    *address = reinterpret_cast<void *>(base);
    *size = length;
    return Success;
}

// Lock held. A non-null old pointer means protect-only. Zero protection
// here is an internal decommit operation and never a public protection.
Status AddressSpace::change(void **address, size_t *size, uint32_t p, uint32_t *old) {
    auto at = reinterpret_cast<uintptr_t>(*address);
    auto it = find(at);
    if (it==regions.end()) return MemoryNotAllocated;
    auto &pages = it->second.pages;
    size_t offset = at-it->first, length = pages.size()*pageSize;
    size_t count = *size;
    if (!count && !offset && !p) count = length;
    if (!count || count>length-offset) return InvalidParameter;
    size_t first = offset/pageSize, end = (offset+count+pageSize-1)/pageSize;
    auto begin = pages.begin()+first, limit = pages.begin()+end;
    if (old && std::find(begin,limit,0)!=limit) return NotCommitted;
    void *base = reinterpret_cast<void *>(it->first+first*pageSize);
    size_t bytes = (end-first)*pageSize;
    if (p) {
        if (mprotect(base,bytes,nativeProtection(p))!=0) return NoMemory;
    } else {
        // Replace only pages inside this reservation. Fresh anonymous pages
        // guarantee zero-filled memory after recommit, even on Darwin.
        if (mmap(base,bytes,PROT_NONE,MAP_PRIVATE|MAP_ANONYMOUS|MAP_FIXED,-1,0)==MAP_FAILED)
            return NoMemory;
    }
    if (old) *old = *begin;
    std::fill(begin,limit,p);
    *address = base;
    *size = bytes;
    return Success;
}

Status AddressSpace::NtProtectVirtualMemory(void **address, size_t *size, uint32_t p, uint32_t *old) {
    if (!address || !size || !old) return InvalidParameter;
    if (nativeProtection(p)<0) return NotSupported;
    std::lock_guard guard(lock);
    return change(address,size,p,old);
}
Status AddressSpace::NtFreeVirtualMemory(void **address, size_t *size, uint32_t flags) {
    if (!address || !size) return InvalidParameter;
    std::lock_guard guard(lock);
    if (flags==Decommit) return change(address,size,0,nullptr);
    if (flags!=Release || *size) return InvalidParameter;
    auto it = regions.find(reinterpret_cast<uintptr_t>(*address));
    if (it==regions.end()) return MemoryNotAllocated;
    size_t length = it->second.pages.size()*pageSize;
    if (munmap(*address,length)!=0) return InvalidParameter;
    reserved -= length;
    regions.erase(it);
    *size = length;
    return Success;
}
Status AddressSpace::NtQueryVirtualMemory(const void *address, MemoryInfo *out) {
    if (!out) return InvalidParameter;
    std::lock_guard guard(lock);
    auto at = reinterpret_cast<uintptr_t>(address);
    auto it = find(at);
    if (it==regions.end()) return MemoryNotAllocated;
    auto &pages = it->second.pages;
    size_t index = (at-it->first)/pageSize, end = index+1;
    while (end<pages.size() && pages[end]==pages[index]) ++end;
    *out = {reinterpret_cast<void *>(it->first),reinterpret_cast<void *>(it->first+index*pageSize),
            (end-index)*pageSize,pages[index] ? Commit : Reserve,pages[index]};
    return Success;
}
}
