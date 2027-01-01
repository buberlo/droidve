# NT executive prototype

DroidVE builds runtime/nt into libdvent.so for ARM64 Android. The implementation uses C++ objects, threads and condition variables inside the app. It implements a small subset of NT event semantics. It is not a bootable kernel, a Windows ABI, a PE loader, or an isolation boundary. No Windows binaries are executed by this module. Only trusted, compiled callers may pass pointers.

The handle table shares object references across duplicates. Closing one handle does not invalidate another. A duplicate cannot acquire extra rights. Waiters pin objects, and a set operation reserves wakeups under the object lock. Notification events stay signaled until reset. Synchronization events release one waiter or retain a single signal. A zero timeout polls, a negative timeout uses relative 100 ns units and a null pointer waits indefinitely. Named objects, absolute deadlines, alertable waits and arbitrary access masks are not implemented.

## Verification

In Android use Host → Virtualization → Test NT executive (experimental). For isolated testing, set ANDROID_HOME and ANDROID_SERIAL, then run `scripts/check_android_nt.sh path/to/DroidVE.apk`. This uses a temporary instrumentation package with the exact native library and worker extracted from the APK and the same Java entry point. The harness requires twelve passing lines and a completion marker.

On 1 January 2027 the REDMAGIC Astra executed the aarch64 tests from APK SHA-256 `a591f276da673d498a9ff4dc067f58b142fdfc2d36592573e93dd311bffd2e21`. Lifetime, rights, polling, relative timeouts, reset, one of four and four of four wakeups passed. Evidence is in nt119-final.log and the 035522 NT-Executive recording. The main installation was left running. The new dialog itself has not been tested on the main installation.

Reference: [Microsoft event objects](https://learn.microsoft.com/en-us/windows-hardware/drivers/kernel/defining-and-using-an-event-object).

## Data memory

Each AddressSpace tracks its own private, anonymous data mappings. Reservations start at 64 KiB boundaries. Region operations use the host page size. Reserve, commit, protect, query, decommit and release are supported on owned mappings. The prototype limits each instance to 256 MiB and accepts no-access, read-only and read/write protections. It does not support requested placement, executable mappings, file-backed sections, process isolation or cross-process operations.

The test covers a two-byte request spanning a page boundary, protection changes, range overflow, cross-instance rejection, zero-filled recommit, preservation of a neighboring page and release by allocation base. On macOS, runtime/tests/nt_memory.cpp independently checks the mapping permissions reported by Mach and runs eight workers through 100 allocation cycles each.

```sh
clang++ -std=c++20 -pthread -fsanitize=address,undefined runtime/nt/memory.cpp runtime/tests/nt_memory.cpp -o /tmp/dve-memory-test
/tmp/dve-memory-test
```

The Astra ran all seven groups on 1 January 2027 with the ARM64 module from APK SHA-256 `6d97c61411f2e6bafb6b2c6c00420f9fdf53c5a1d4cdba604f9b0a1dda7b7f0b`. The isolated harness reported NT_CHECK_COMPLETE and exited zero. See nt120-final.log and the 035849 NT-Memory recording. Native permission inspection and the 800-cycle concurrency test were run separately on macOS with AddressSanitizer and UndefinedBehaviorSanitizer.

## Worker processes

The Android supervisor starts two instances of the packaged ARM64 ELF executable libdvent_worker.so. The worker has a fixed protocol, an independent event table and an anonymous memory region. It exits when the parent closes the channel or after 30 seconds of inactivity. Both processes run under the same application UID. Separate address spaces do not isolate private files or permissions. Process creation and termination are provided by Android. This is not an implementation of Windows process creation or executable loading.

The isolated Astra run using APK SHA-256 `d180dbded82e5c7cfce4a37d8922447ce75649c96a46464067425f68103d05f7` passed all ten checks. PIDs 14799 and 14806 retained distinct values and event states. A timed wait expired, the first process exited with status 65 and the second still answered queries before termination with status 143. Neither remained after cleanup. See nt121.log and the NT-Processes recording. The main installation was not replaced.

The separate host test also covers invalid requests and a closed parent channel.

```sh
clang++ -std=c++20 -pthread -fsanitize=address,undefined runtime/nt/{executive,memory,worker,contract/file}.cpp -o /tmp/dve-nt-worker
python3 runtime/tests/nt_worker.py /tmp/dve-nt-worker
```

## ARM64 compatibility comparison

The same `runtime/nt/contract/check.cpp` source compiles into the Android library and into a separate ARM64 Windows console executable. The native version calls the DroidVE event and memory implementation through typed adapters. The PE version imports the corresponding calls from ntdll.dll and exits through RtlExitUserProcess. The PE version is a test fixture, never executed by the Android library.

Build the Windows fixture with `scripts/build_nt_contract.sh /tmp/dve-contract` using LLVM and lld-link. The executable creates a synchronization event, polls it before and after signaling, verifies automatic reset and closes the handle. It then allocates data memory, checks alignment, writes to the second 4 KiB page, decommits and recommits the region, checks for zero fill and releases it. Success returns 73. Codes 11–16 identify event failures and 21–27 identify memory failures. A zero process exit alone is insufficient. Run only on a disposable test guest.

The native check can also run locally.

```sh
clang++ -std=c++20 -pthread -fsanitize=address,undefined runtime/nt/{executive,memory,check,contract/check}.cpp -o /tmp/dve-contract-native
/tmp/dve-contract-native
```

On 1 January 2027 the Astra executed the PE fixture (SHA-256 `0742d5b833684159bccb8f86ced9fd02936907ff5ea0021ebe5d64b0f667ce2c`) under Wine 10.0 in the ARM64 Linux guest. It exited with 73. The Android module from APK `3dfabba29d1987eb74919988df261c023701badf40f2374cb8bbbe20b17a47bb` independently returned 73 and passed all eleven groups in the temporary Android test package. See ref122.log, nt122.log and the NT-Wine-Reference and NT-Contract recordings. This compares a narrow set of operations with Wine, not with Microsoft Windows. No general PE loading is implied.

## Linked ARM64 fixture

Set `DROIDVE_NT_CONTRACT=1` for the optional test build. The builder compiles the single in-tree Windows fixture with LLVM and verifies the entire PE against the reference SHA-256 above. It fails on different output, including toolchain drift. The Android linker incorporates the unchanged 544-byte code section into a separate ELF executable and binds its seven fixed imports to the in-tree adapters. A link assertion checks the relative layout. The Android worker has separate executable and writable segments and the import table is inside GNU RELRO. There is no runtime image mapper, arbitrary input or executable data allocation. This test runs without Wine, a Linux guest or KVM.

On 1 January 2027 the Astra ran the isolated test from APK SHA-256 `1dfd2ab2c6c299c549e5c9d2a0c2d2d2399b80c98c40d411d8ea0e05847cf79f`. The extracted .ntcheck code bytes matched the original PE .text byte-for-byte, SHA-256 `f75b167bce789825cb8fd8efbffae5cf026b1b77fcddfc37cc56ddbf4f0af1f1`. The linked worker returned 73. That optional build required twelve passing lines, including this separate exit check. Byte equality is not instruction coverage. The complete PE file was not loaded at runtime. See nt123.log and the NT-Linked-ARM64 recording.

## Synchronous file operations

The worker can create a private temporary file in its working directory. It immediately unlinks the name and keeps an open descriptor. File handles use the executive's existing handle table with object type checks, rights reduction on duplication and shared lifetime and file position. Only synchronous reads and writes with nonnegative explicit offsets or the current position are supported. This does not implement Windows paths, asynchronous I/O, sharing modes or a Windows filesystem.

Run `DROIDVE_FILE_CHECK=1 scripts/build_nt_contract.sh /tmp/dve-contract` to build the separate Windows file fixture. It uses CreateFileW with create-new and delete-on-close in a disposable working directory. Both variants write ABCD, overwrite byte two with Z, read D using the resulting file position, check end of file and read back ABZD with a short read. Success returns 74. The native version uses the worker scratch file and runs independently from the pinned 544-byte event and memory fixture. The optional linked build now requires thirteen passing lines.

On 1 January 2027 the Windows ARM64 program under Wine 10.0 and the Android worker independently returned 74 on the Astra. The test APK digest was `6dae0a17be2dbc411b3ec4ac536959d55a162d3d189309ee5ada54baf6624e97`. All thirteen groups passed in the temporary package. See ref124.log, nt124.log, NT-File-Wine and NT-File-ARM64. Additional host tests in runtime/tests/nt_file.cpp cover duplicate handles, rights, object types, range overflow, shared position and close.

## Desktop preview

Open **New Guest → Interactive session → DroidVE NT · Desktop → Start desktop**. The browser renders the desktop inside DroidVE. Notepad, Task Manager and Settings are web views of one Android worker session. They are not Microsoft programs. The centered taskbar switches windows. Search the Start menu, drag title bars, double-click to maximize, or select Full screen. The task manager reports the PID of the worker and the byte count acknowledged by its temporary file.

The authenticated controller accepts one concurrent scratchpad over a same-origin WebSocket. The only supported operations are saving and restoring a UTF-8 note up to 65,536 bytes. The worker stores the note in an unlinked temporary file via the NT file API. The browser keeps edits locally until Save or Ctrl/Cmd+S. Ending the session, leaving the desktop, or five minutes without a request removes the server copy. A disconnected tab can still contain the draft. There is no durable document storage, automatic backup or independent Windows desktop session.

On 1 January 2027 the Astra lab ran the controller and worker extracted from APK SHA-256 `e631689c1b40fafd1024f0380a1db6d50c3e9e73775cbcafb532be08de6388d5`. Mac Chrome loaded the embedded assets over the forwarded HTTPS connection. Android confirmed worker PID 19599. Saving and restoring a 115-byte multilingual note preserved the text. Start menu search, changing the wallpaper, dragging, minimizing, maximizing and full screen worked. A new session received PID 19665 and had no saved note. Closing it removed the process and temporary directory. Browser viewport checks at 1280×720, 820×1180, 390×844 and 844×390 tested horizontal bounds. The small landscape task pane scrolls. No physical touch or Android WebView acceptance is implied. See win126.log, size126.log, menu126.png and the NT-Desktop-Final clip.

### Windows apps on the desktop

The Windows apps panel reads the native Windows inventory. Android WebView offers the embedded PocketNT setup and a local file picker when ready. Remote users can connect after the tablet shares a running session. Checking the executable header in the browser performs no installation, upload or execution.

The Astra lab served the packaged UI from the pntdesk-out build to Mac Chrome. Android confirmed worker PID 20336. The panel reported Setup required and identified the local ARM64 test executable (pnt127.log, pnt127.png, NT-PocketNT clip). Only offline fixtures exercised shared, connected and unshared console states. Opening an actual Windows app from the panel still requires a prepared environment and a separate device test.
