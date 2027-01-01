#include "memory.h"
#include <atomic>
#include <chrono>
#include <thread>
#include <string>
#include <array>
using namespace dve::nt;
using namespace std::chrono_literals;

extern "C" int ntContract();
namespace {
struct Owned {
    Handle h = 0;
    ~Owned(){ if (h) NtClose(h); }
};
#define CHECK(expr) if (!(expr)) return "FAIL: " #expr
std::string check() {
    constexpr int64_t poll = 0, deadline = -3000000;
    constexpr uint32_t full = Modify | Synchronize;
    Owned original, reader;
    CHECK(NtCreateEvent(&original.h,full,nullptr,SynchronizationEvent,false)==Success);
    CHECK(DuplicateHandle(original.h,Synchronize,&reader.h)==Success);
    CHECK(NtSetEvent(reader.h)==AccessDenied);
    Handle denied;
    CHECK(DuplicateHandle(reader.h,full,&denied)==AccessDenied);
    CHECK(NtWaitForSingleObject(reader.h,false,&poll)==Timeout);
    int32_t previous = -1;
    CHECK(NtSetEvent(original.h,&previous)==Success && !previous);
    CHECK(NtSetEvent(original.h,&previous)==Success && previous);
    CHECK(NtClose(original.h)==Success);
    CHECK(NtSetEvent(original.h)==InvalidHandle);
    original.h = 0;
    CHECK(NtWaitForSingleObject(reader.h,false,&poll)==Success);
    CHECK(NtWaitForSingleObject(reader.h,false,&poll)==Timeout);
    for (auto kind : {NotificationEvent,SynchronizationEvent}) {
        Owned e;
        CHECK(NtCreateEvent(&e.h,full,nullptr,kind,false)==Success);
        std::atomic<int> ready{0}, woke{0}, expired{0};
        std::array<std::thread,4> threads;
        try {
            for (auto &t:threads) t = std::thread([&]{
                ++ready;
                auto status = NtWaitForSingleObject(e.h,false,&deadline);
                if (status==Success) ++woke;
                if (status==Timeout) ++expired;
            });
        } catch (...) {
            for (auto &t:threads) if(t.joinable()) t.join();
            return "FAIL: worker creation";
        }
        for (int i=0;i<100 && ready<4;i++) std::this_thread::sleep_for(1ms);
        NtSetEvent(e.h);
        for (auto &t:threads) t.join();
        CHECK(woke==(kind==NotificationEvent ? 4 : 1));
        CHECK(woke+expired==4);
        CHECK(NtResetEvent(e.h,&previous)==Success && previous==(kind==NotificationEvent));
        CHECK(NtWaitForSingleObject(e.h,false,&poll)==Timeout);
    }
    AddressSpace vm, isolated;
    const auto page = vm.pageSize;
    size_t length = 3*page-1;
    void *base = nullptr;
    CHECK(vm.NtAllocateVirtualMemory(&base,&length,Reserve,ReadWrite)==Success);
    CHECK(length==3*page && reinterpret_cast<uintptr_t>(base)%65536==0);
    MemoryInfo info{};
    CHECK(vm.NtQueryVirtualMemory(base,&info)==Success && info.state==Reserve && info.size==length);
    CHECK(isolated.NtQueryVirtualMemory(base,&info)==MemoryNotAllocated);
    auto bytes = static_cast<volatile uint8_t *>(base);
    void *part = static_cast<uint8_t *>(base)+page-1;
    size_t n = 2;
    uint32_t old = 0;
    CHECK(vm.NtProtectVirtualMemory(&part,&n,ReadOnly,&old)==NotCommitted);
    CHECK(vm.NtAllocateVirtualMemory(&part,&n,Commit,ReadWrite)==Success);
    CHECK(part==base && n==page*2);
    bytes[0]=23;
    bytes[page]=42;
    CHECK(vm.NtProtectVirtualMemory(&part,&n,ReadOnly,&old)==Success && old==ReadWrite);
    CHECK(bytes[0]==23 && bytes[page]==42);
    CHECK(vm.NtQueryVirtualMemory(part,&info)==Success && info.protection==ReadOnly && info.size==2*page);
    CHECK(vm.NtProtectVirtualMemory(&part,&n,ReadWrite,&old)==Success && old==ReadOnly);
    part = static_cast<uint8_t *>(base)+page;
    n = 1;
    CHECK(vm.NtFreeVirtualMemory(&part,&n,Decommit)==Success && n==page);
    CHECK(vm.NtAllocateVirtualMemory(&part,&n,Commit,ReadWrite)==Success);
    CHECK(bytes[0]==23 && bytes[page]==0);
    n = SIZE_MAX;
    CHECK(vm.NtFreeVirtualMemory(&part,&n,Decommit)==InvalidParameter);
    n = 0;
    CHECK(vm.NtFreeVirtualMemory(&part,&n,Release)==MemoryNotAllocated);
    CHECK(vm.NtFreeVirtualMemory(&base,&n,Release)==Success && n==length);
    CHECK(vm.NtQueryVirtualMemory(base,&info)==MemoryNotAllocated);
    CHECK(vm.NtFreeVirtualMemory(&base,&n,Release)==InvalidParameter);
    CHECK(ntContract()==73);
    return "PASS   NT contract returned 73\nPASS   Handle lifetime and access rights\nPASS   Synchronization event: 1 of 4 threads\nPASS   Notification event: 4 of 4 threads\nPASS   Reset, polling and relative timeout\nPASS   Reserve, commit and page boundaries\nPASS   Protection and region queries\nPASS   Zero-filled recommit and release";
}
}
#ifdef __ANDROID__
#include <jni.h>
extern "C" JNIEXPORT jstring JNICALL
Java_de_droidve_app_NtExecutive_runChecks(JNIEnv *env,jclass) {
    try { return env->NewStringUTF(check().c_str()); }
    catch (...) { return env->NewStringUTF("FAIL: native runtime error"); }
}
#else
#include <iostream>
int main(){ auto result=check(); std::cout<<result<<std::endl; return result.find("FAIL") == 0; }
#endif
