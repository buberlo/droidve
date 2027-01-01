#include "executive.h"
#include <chrono>
#include <unistd.h>
#include <fcntl.h>
#include <cerrno>
#include <cstdlib>
#include <variant>
#include <condition_variable>
#include <memory>
#include <mutex>
#include <unordered_map>

namespace dve::nt {
namespace {
struct Waiter {
    bool released = false;
    Waiter *next = nullptr;
    std::condition_variable changed;
};
struct Event {
    const EventType type;
    bool signaled;
    std::mutex lock;
    Waiter *head = nullptr, *tail = nullptr;
    Event(EventType t, bool s) : type(t), signaled(s) {}
};
struct File {
    int fd = -1;
    int64_t position = 0;
    std::mutex lock;
    ~File(){ if (fd>=0) close(fd); }
};
struct Entry {
    std::variant<std::shared_ptr<Event>,std::shared_ptr<File>> object;
    uint32_t rights;
};
std::mutex tableLock;
std::unordered_map<Handle,Entry> table;
Handle next = 4;

// Never recycle a stale handle. Waiters pin the object while sleeping.
Status insert(Entry entry, Handle *out) {
    if (!next || table.size() >= 65536) return NoMemory;
    try {
        table.emplace(next, entry);
    } catch (const std::bad_alloc &) { return NoMemory; }
    *out = next;
    next += 4;
    return Success;
}
template<class T> Status reference(Handle h, uint32_t rights, std::shared_ptr<T> &object) {
    std::lock_guard guard(tableLock);
    auto it = table.find(h);
    if (it == table.end()) return InvalidHandle;
    if (rights & ~it->second.rights) return AccessDenied;
    auto typed = std::get_if<std::shared_ptr<T>>(&it->second.object);
    if (!typed) return TypeMismatch;
    object = *typed;
    return Success;
}
Status update(Handle h, bool value, int32_t *previous) {
    std::shared_ptr<Event> event;
    if (auto s = reference(h, Modify, event)) return s;
    std::lock_guard guard(event->lock);
    if (previous) *previous = event->signaled;
    event->signaled = value;
    // Reserve wakeups under the lock. A rapid reset must not revoke them.
    while (value && event->head) {
        auto waiter = event->head;
        event->head = waiter->next;
        if (!event->head) event->tail = nullptr;
        waiter->released = true;
        waiter->changed.notify_one();
        if (event->type == SynchronizationEvent) {
            event->signaled = false;
            break;
        }
    }
    return Success;
}
}

Status NtCreateEvent(Handle *out, uint32_t rights, const void *attributes,
                     EventType type, bool initial) {
    if (!out || (type != NotificationEvent && type != SynchronizationEvent))
        return InvalidParameter;
    if (attributes || (rights & ~(Modify | Synchronize))) return NotSupported;
    std::lock_guard guard(tableLock);
    try {
        return insert({std::make_shared<Event>(type, initial), rights}, out);
    } catch (const std::bad_alloc &) { return NoMemory; }
}
Status DuplicateHandle(Handle source, uint32_t rights, Handle *out) {
    if (!out) return InvalidParameter;
    std::lock_guard guard(tableLock);
    auto it = table.find(source);
    if (it==table.end()) return InvalidHandle;
    if (rights & ~it->second.rights) return AccessDenied;
    return insert({it->second.object, rights}, out);
}

Status CreateScratchFile(Handle *out) {
    if (!out) return InvalidParameter;
    std::shared_ptr<File> f;
    try { f = std::make_shared<File>(); }
    catch (const std::bad_alloc &) { return NoMemory; }
    char name[] = ".dve-nt-XXXXXX";
    f->fd = mkstemp(name);
    if (f->fd<0 || unlink(name)!=0 || fcntl(f->fd,F_SETFD,FD_CLOEXEC)<0) return IoError;
    std::lock_guard guard(tableLock);
    return insert({f,FileRead|FileWrite},out);
}

static Status transfer(Handle h,IoStatus *io,void *data,uint32_t length,const int64_t *offset,bool write) {
    if (!io || (!data && length)) return InvalidParameter;
    *io = {Success,0};
    std::shared_ptr<File> f;
    if (auto s=reference(h,write ? FileWrite : FileRead,f)) return io->status=s;
    std::lock_guard guard(f->lock);
    auto at = offset ? *offset : f->position;
    if (at<0 || at>INT64_MAX-length) return io->status=InvalidParameter;
    ssize_t n;
    do {
        n = write ? pwrite(f->fd,data,length,at) : pread(f->fd,data,length,at);
    } while (n<0 && errno==EINTR);
    if (n<0) return io->status=IoError;
    if (n==0 && length && !write) return io->status=EndOfFile;
    io->information = static_cast<uintptr_t>(n);
    f->position = at+n;
    return Success;
}
Status NtReadFile(Handle h,IoStatus *io,void *data,uint32_t length,const int64_t *offset) {
    return transfer(h,io,data,length,offset,false);
}
Status NtWriteFile(Handle h,IoStatus *io,const void *data,uint32_t length,const int64_t *offset) {
    return transfer(h,io,const_cast<void *>(data),length,offset,true);
}
Status NtClose(Handle h) {
    std::lock_guard guard(tableLock);
    return table.erase(h) ? Success : InvalidHandle;
}
Status NtSetEvent(Handle h, int32_t *previous) { return update(h,true,previous); }
Status NtResetEvent(Handle h, int32_t *previous) { return update(h,false,previous); }
Status NtWaitForSingleObject(Handle h, bool alertable, const int64_t *timeout) {
    using namespace std::chrono;
    if (alertable || (timeout && *timeout > 0)) return NotSupported;
    std::shared_ptr<Event> event;
    if (auto s = reference(h, Synchronize, event)) return s;
    std::unique_lock lock(event->lock);
    if (event->signaled) {
        if (event->type == SynchronizationEvent) event->signaled = false;
        return Success;
    }
    if (timeout && *timeout == 0) return Timeout;
    // NT relative delays use negative 100 ns units.
    if (timeout && *timeout < -INT64_MAX/100) return InvalidParameter;
    auto delay = nanoseconds(timeout ? -*timeout * 100 : 0);
    if (delay > steady_clock::time_point::max() - steady_clock::now())
        return InvalidParameter;
    Waiter waiter;
    if (event->tail) event->tail->next = &waiter;
    else event->head = &waiter;
    event->tail = &waiter;
    auto released = [&]{ return waiter.released; };
    if (!timeout) waiter.changed.wait(lock,released);
    else if (!waiter.changed.wait_for(lock,delay,released)) {
        Waiter *prev = nullptr;
        for (auto p = event->head; p != &waiter; p = p->next) prev = p;
        if (prev) prev->next = waiter.next;
        else event->head = waiter.next;
        if (event->tail == &waiter) event->tail = prev;
        return Timeout;
    }
    return Success;
}
}
