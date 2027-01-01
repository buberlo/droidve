#include "../nt/executive.h"
#include <cassert>
using namespace dve::nt;

int main(){
    Handle writer{}, reader{}, event{};
    assert(CreateScratchFile(&writer)==Success);
    assert(DuplicateHandle(writer,FileRead,&reader)==Success);
    assert(NtCreateEvent(&event,Modify,nullptr,NotificationEvent,false)==Success);
    IoStatus io{};
    const char text[]="ABCD";
    assert(NtWriteFile(reader,&io,text,4,nullptr)==AccessDenied);
    assert(NtWriteFile(event,&io,text,4,nullptr)==TypeMismatch);
    assert(NtSetEvent(writer)==TypeMismatch);
    assert(NtWriteFile(writer,&io,text,4,nullptr)==Success && io.information==4);
    int64_t at=0;
    char data[2]{};
    assert(NtReadFile(reader,&io,data,2,&at)==Success && data[1]=='B');
    at=INT64_MAX;
    assert(NtReadFile(writer,&io,data,2,&at)==InvalidParameter);
    assert(NtReadFile(writer,&io,data,1,nullptr)==Success && data[0]=='C');
    assert(NtClose(writer)==Success);
    assert(NtReadFile(reader,&io,data,2,nullptr)==Success && io.information==1 && data[0]=='D');
    assert(NtReadFile(reader,&io,data,2,nullptr)==EndOfFile && io.information==0);
    assert(NtClose(reader)==Success && NtClose(event)==Success);
}
