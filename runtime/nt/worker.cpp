// Fixed, trusted ARM64 worker. Each process owns its NT table and data space.
#include "memory.h"
#include <cstdio>
#include <string_view>
#include <unistd.h>
#include <poll.h>
#include <cerrno>

using namespace dve::nt;

int fileContract();
int scratchSession();
int main(int argc,char **argv) {
    if (argc==2 && std::string_view(argv[1])=="--scratch") return scratchSession();
    if (argc!=1) return 9;
    AddressSpace vm;
    void *base = nullptr;
    size_t size = 1;
    Handle event{};
    if (vm.NtAllocateVirtualMemory(&base,&size,Reserve|Commit,ReadWrite)!=Success ||
        NtCreateEvent(&event,Synchronize|Modify,nullptr,NotificationEvent,false)!=Success)
        return 1;
    auto cell = static_cast<volatile uint8_t *>(base);
    std::printf("READY %d\n",static_cast<int>(getpid()));
    std::fflush(stdout);
    // A closed parent channel or an idle session must not leave an orphan.
    for (;;) {
        pollfd input{STDIN_FILENO,POLLIN,0};
        int ready;
        do { ready = poll(&input,1,30000); } while (ready<0 && errno==EINTR);
        if (ready<=0) return 2;
        uint8_t command;
        if (read(STDIN_FILENO,&command,1)!=1) break;
        constexpr int64_t pollOnly = 0;
        switch (command) {
            case 'F':
                std::printf("FILE %d\n",fileContract());
                std::fflush(stdout);
                continue;
            case 'A': case 'B': *cell = command; break;
            case 'S': if (NtSetEvent(event)!=Success) return 3; break;
            case '?': break;
            case 'Q': {
                int code = *cell;
                size = 0;
                if (NtClose(event)!=Success || vm.NtFreeVirtualMemory(&base,&size,Release)!=Success)
                    return 4;
                return code;
            }
            default: return 5;
        }
        auto state = NtWaitForSingleObject(event,false,&pollOnly);
        if (state!=Timeout && state!=Success) return 6;
        std::printf("%u %u\n",static_cast<unsigned>(*cell),state==Success ? 1u : 0u);
        std::fflush(stdout);
    }
    return 0;
}
