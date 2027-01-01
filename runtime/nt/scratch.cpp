#include "memory.h"
#include <cstdio>
#include <cstring>

using namespace dve::nt;

// Fixed messages on private process pipes. No path, command or handle input.
int scratchSession() {
    AddressSpace vm;
    void *buffer = nullptr;
    size_t capacity = 65536;
    if (vm.NtAllocateVirtualMemory(&buffer,&capacity,Reserve|Commit,ReadWrite)!=Success)
        return 1;
    Handle file = 0;
    uint32_t saved = 0;
    std::puts("NT1");
    std::fflush(stdout);
    while (true) {
        int op = std::getchar();
        if (op==EOF) break;
        int64_t start = 0;
        IoStatus io{};
        if (op=='W') {
            uint32_t n;
            if (std::fread(&n,4,1,stdin)!=1 || n>65536 ||
                std::fread(buffer,1,n,stdin)!=n) return 2;
            Handle next{};
            if (CreateScratchFile(&next)!=Success ||
                NtWriteFile(next,&io,buffer,n,&start)!=Success || io.information!=n) return 3;
            if (file) NtClose(file);
            file = next;
            saved = n;
            std::memset(buffer,0,n);
        } else if (op=='R' && file) {
            if (NtReadFile(file,&io,buffer,saved,&start)!=Success || io.information!=saved)
                return 4;
        } else return 5;
        if (std::fwrite(&saved,4,1,stdout)!=1) return 6;
        if (op=='R' && std::fwrite(buffer,1,saved,stdout)!=saved) return 7;
        if (std::fflush(stdout)!=0) return 8;
    }
    if (file) NtClose(file);
    return 0;
}
