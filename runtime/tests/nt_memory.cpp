#include "../nt/memory.h"
#include <cassert>
#include <thread>
#include <array>
#ifdef __APPLE__
#include <mach/mach.h>
#include <mach/mach_vm.h>
#endif

using namespace dve::nt;
#ifdef __APPLE__
static int protection(void *base) {
    mach_vm_address_t a = reinterpret_cast<mach_vm_address_t>(base);
    mach_vm_size_t size = 0;
    vm_region_basic_info_data_64_t info{};
    mach_msg_type_number_t count = VM_REGION_BASIC_INFO_COUNT_64;
    mach_port_t object = MACH_PORT_NULL;
    kern_return_t result = mach_vm_region(mach_task_self(), &a, &size,
        VM_REGION_BASIC_INFO_64, reinterpret_cast<vm_region_info_t>(&info), &count, &object);
    if (object!=MACH_PORT_NULL) mach_port_deallocate(mach_task_self(),object);
    assert(result==KERN_SUCCESS && a<=reinterpret_cast<uintptr_t>(base));
    return info.protection;
}
#endif

int main() {
    AddressSpace vm;
    void *base = nullptr;
    size_t n = 1;
    assert(vm.NtAllocateVirtualMemory(&base,&n,Reserve,ReadWrite)==Success);
#ifdef __APPLE__
    assert(protection(base)==VM_PROT_NONE);
#endif
    assert(vm.NtAllocateVirtualMemory(&base,&n,Commit,ReadWrite)==Success);
#ifdef __APPLE__
    assert(protection(base)==(VM_PROT_READ|VM_PROT_WRITE));
#endif
    uint32_t old;
    assert(vm.NtProtectVirtualMemory(&base,&n,ReadOnly,&old)==Success);
#ifdef __APPLE__
    assert(protection(base)==VM_PROT_READ);
#endif
    assert(vm.NtFreeVirtualMemory(&base,&n,Decommit)==Success);
#ifdef __APPLE__
    assert(protection(base)==VM_PROT_NONE);
#endif
    n=0;
    assert(vm.NtFreeVirtualMemory(&base,&n,Release)==Success);
    std::array<std::thread,8> workers;
    for (auto &worker:workers) worker=std::thread([&]{
        for(int i=0;i<100;i++){
            void *p=nullptr;
            size_t bytes=i+1;
            assert(vm.NtAllocateVirtualMemory(&p,&bytes,Reserve|Commit,ReadWrite)==Success);
            auto first=static_cast<volatile unsigned char *>(p);
            assert(*first==0);
            *first=42;
            MemoryInfo info;
            assert(vm.NtQueryVirtualMemory(p,&info)==Success && info.size==vm.pageSize);
            bytes=0;
            assert(vm.NtFreeVirtualMemory(&p,&bytes,Release)==Success);
        }
    });
    for (auto &worker:workers) worker.join();
}
