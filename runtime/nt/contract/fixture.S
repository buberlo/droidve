// Fixed executable from scripts/build_nt_contract.sh, verified before assembly.
.section .dve_contract,"ax",%progbits
.global dve_contract
.hidden dve_contract
dve_contract:
.incbin "nt-contract.exe", 0x400, 0x220
.global main
.type main,%function
.set main, dve_contract+0x208

.section .dve_contract_imports,"aw",%progbits
.space 0x68
.global dve_imports
.hidden dve_imports
dve_imports:
.quad NtAllocateVirtualMemory
.quad NtClose
.quad NtCreateEvent
.quad NtFreeVirtualMemory
.quad NtSetEvent
.quad NtWaitForSingleObject
.quad RtlExitUserProcess
