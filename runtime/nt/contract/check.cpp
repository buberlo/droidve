// One source, two independent implementations. No CRT or Windows SDK required.
using Word = unsigned int;
using Size = __UINTPTR_TYPE__;
using Delay = long long;
static_assert(sizeof(Size)==8 && sizeof(Word)==4);

#ifdef _WIN32
extern "C" {
__declspec(dllimport) Word NtCreateEvent(Size*, Word, const void*, Word, unsigned char);
__declspec(dllimport) Word NtSetEvent(Size, int*);
__declspec(dllimport) Word NtWaitForSingleObject(Size, unsigned char, const Delay*);
__declspec(dllimport) Word NtClose(Size);
__declspec(dllimport) Word NtAllocateVirtualMemory(Size,void**,Size,Size*,Word,Word);
__declspec(dllimport) Word NtFreeVirtualMemory(Size,void**,Size*,Word);
__declspec(dllimport) void RtlExitUserProcess(Word);
}
#else
#include "../memory.h"
#ifdef DVE_LINK_CONTRACT
#include <cstdlib>
extern "C" {
[[noreturn]] void RtlExitUserProcess(Word status) { std::_Exit(static_cast<int>(status)); }
#else
namespace {
#endif
dve::nt::AddressSpace space;
Word NtCreateEvent(Size *out,Word access,const void *attr,Word type,unsigned char initial) {
    return dve::nt::NtCreateEvent(out,access,attr,static_cast<dve::nt::EventType>(type),initial);
}
Word NtSetEvent(Size h,int *old) { return dve::nt::NtSetEvent(h,old); }
Word NtWaitForSingleObject(Size h,unsigned char alert,const Delay *timeout) {
    int64_t value = timeout ? *timeout : 0;
    return dve::nt::NtWaitForSingleObject(h,alert,timeout ? &value : nullptr);
}
Word NtClose(Size h) { return dve::nt::NtClose(h); }
Word NtAllocateVirtualMemory(Size process,void **p,Size bits,Size *n,Word flags,Word prot) {
    if (process!=~Size(0) || bits) return dve::nt::NotSupported;
    return space.NtAllocateVirtualMemory(p,n,flags,prot);
}
Word NtFreeVirtualMemory(Size process,void **p,Size *n,Word flags) {
    if (process!=~Size(0)) return dve::nt::NotSupported;
    return space.NtFreeVirtualMemory(p,n,flags);
}
}
#endif

#ifndef DVE_LINK_CONTRACT
// Distinct return codes identify the first divergent operation. A nonzero
// success sentinel distinguishes execution from a launcher returning zero.
extern "C" int ntContract() {
    Size handle = 0;
    Delay poll = 0;
    constexpr Size current = ~Size(0);
    if (NtCreateEvent(&handle,0x100002,nullptr,1,0)) return 11;
    if (NtWaitForSingleObject(handle,0,&poll)!=0x102) return 12;
    int previous = -1;
    if (NtSetEvent(handle,&previous) || previous!=0) return 13;
    if (NtWaitForSingleObject(handle,0,&poll)) return 14;
    if (NtWaitForSingleObject(handle,0,&poll)!=0x102) return 15;
    if (NtClose(handle)) return 16;
    void *base = nullptr;
    Size bytes = 8192;
    if (NtAllocateVirtualMemory(current,&base,0,&bytes,0x3000,4)) return 21;
    if (!base || bytes<8192 || (reinterpret_cast<Size>(base)&65535)) return 22;
    auto data = static_cast<volatile unsigned char *>(base);
    if (data[8191]!=0) return 23;
    data[8191] = 73;
    if (NtFreeVirtualMemory(current,&base,&bytes,0x4000)) return 24;
    if (NtAllocateVirtualMemory(current,&base,0,&bytes,0x1000,4)) return 25;
    if (static_cast<volatile unsigned char *>(base)[8191]!=0) return 26;
    bytes = 0;
    if (NtFreeVirtualMemory(current,&base,&bytes,0x8000)) return 27;
    return 73;
}
#ifdef _WIN32
extern "C" void entry() { RtlExitUserProcess(ntContract()); }
#endif
#endif
