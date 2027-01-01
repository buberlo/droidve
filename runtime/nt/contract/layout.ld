/* Only the fixed, source-built NT test. Keep its two ARM64 pages adjacent
   while separating code and imports on 16 KiB Android systems. */
SECTIONS {
  .ntcheck ALIGN(16384) : {
    . += 0x3000;
    KEEP(*(.dve_contract))
    . = ALIGN(16384);
  }
  .data.rel.ro ALIGN(16384) : {
    KEEP(*(.dve_contract_imports))
    *(.data.rel.ro .data.rel.ro.*)
  }
}
INSERT BEFORE .tdata;
ASSERT(dve_imports == dve_contract + 0x1068, "Unexpected test layout")
