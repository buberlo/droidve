// Synchronous file test. Only a fresh delete-on-close file is used.
using Word = unsigned int;
using Size = __UINTPTR_TYPE__;
using Offset = long long;
#ifdef _WIN32
struct Io { Size status, information; };
extern "C" {
__declspec(dllimport) Size CreateFileW(const wchar_t*,Word,Word,void*,Word,Word,Size);
__declspec(dllimport) Word NtReadFile(Size,Size,void*,void*,Io*,void*,Word,Offset*,void*);
__declspec(dllimport) Word NtWriteFile(Size,Size,void*,void*,Io*,void*,Word,Offset*,void*);
__declspec(dllimport) Word NtClose(Size);
__declspec(dllimport) void RtlExitUserProcess(Word);
}
static Word transfer(Size h, bool write, Io *io, void *data, Word n, Offset *offset) {
    auto fn = write ? NtWriteFile : NtReadFile;
    return fn(h,0,nullptr,nullptr,io,data,n,offset,nullptr);
}
#else
#include "../executive.h"
using Io = dve::nt::IoStatus;
static Word transfer(Size h, bool write, Io *io, void *data, Word n, Offset *offset) {
    int64_t at = offset ? *offset : 0;
    auto pos = offset ? &at : nullptr;
    return write ? dve::nt::NtWriteFile(h,io,data,n,pos) : dve::nt::NtReadFile(h,io,data,n,pos);
}
#endif

static int testFile(Size file) {
    Io io{};
    Offset start=0, middle=2;
    char data[] = {'A','B','C','D'};
    if (transfer(file,true,&io,data,4,nullptr) || io.information!=4) return 31;
    char patch='Z';
    if (transfer(file,true,&io,&patch,1,&middle) || io.information!=1) return 32;
    char buf[5]{};
    if (transfer(file,false,&io,buf,1,nullptr) || io.information!=1 || buf[0]!='D') return 33;
    if (transfer(file,false,&io,buf,1,nullptr)!=0xc0000011) return 34;
    if (transfer(file,false,&io,buf,5,&start) || io.information!=4) return 35;
    if (buf[0]!='A'||buf[1]!='B'||buf[2]!='Z'||buf[3]!='D') return 36;
    return 74;
}
#ifdef _WIN32
extern "C" void entry() {
    Size f = CreateFileW(L"dve-contract.tmp",0xc0000000,0,nullptr,1,0x04000100,0);
    if (f==~Size(0)) { RtlExitUserProcess(30); return; }
    int code=testFile(f);
    RtlExitUserProcess(NtClose(f) ? 37 : code);
}
#else
int fileContract() {
    Size f=0;
    if (dve::nt::CreateScratchFile(&f)) return 30;
    int code=testFile(f);
    return dve::nt::NtClose(f) ? 37 : code;
}
#endif
