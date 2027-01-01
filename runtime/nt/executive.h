#pragma once
#include <cstdint>

// A process-local subset of the NT interface. Callers must supply valid
// pointers. No pointers or handles cross a process or trust boundary.
namespace dve::nt {
using Handle = uintptr_t;
using Status = uint32_t;
constexpr Status Success = 0, Timeout = 0x102, InvalidHandle = 0xc0000008,
    AccessDenied = 0xc0000022, InvalidParameter = 0xc000000d,
    NoMemory = 0xc0000017, NotSupported = 0xc00000bb;
constexpr uint32_t Modify = 2, Synchronize = 0x100000;
enum EventType : uint32_t { NotificationEvent, SynchronizationEvent };

constexpr uint32_t FileRead = 1, FileWrite = 2;
constexpr Status TypeMismatch=0xc0000024, EndOfFile=0xc0000011, IoError=0xc0000185;
struct IoStatus { Status status; uintptr_t information; };
Status CreateScratchFile(Handle *out);
Status NtReadFile(Handle h, IoStatus *io, void *data, uint32_t length, const int64_t *offset);
Status NtWriteFile(Handle h, IoStatus *io, const void *data, uint32_t length, const int64_t *offset);

Status NtCreateEvent(Handle *out, uint32_t rights, const void *attributes,
                     EventType type, bool initial);
Status DuplicateHandle(Handle source, uint32_t rights, Handle *out);
Status NtSetEvent(Handle h, int32_t *previous = nullptr);
Status NtResetEvent(Handle h, int32_t *previous = nullptr);
Status NtWaitForSingleObject(Handle h, bool alertable, const int64_t *timeout);
Status NtClose(Handle h);
}
