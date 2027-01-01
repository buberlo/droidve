"""Prepare pinned Android QEMU binaries, firmware and offline noVNC resources."""
import concurrent.futures, hashlib, os, re, shutil, subprocess
from pathlib import Path

repo = Path(__file__).resolve().parents[1]
work = Path(os.environ.get("DROIDVE_WORK_DIR",repo/".droidve-work")).resolve()/"vm"
work.mkdir(parents=True,exist_ok=True)
os.chdir(work)
def fetch(row):
    digest,url=row.split()
    dest=Path(url.split("/")[-1].split("_")[0]+".deb" if url.endswith(".deb") else url.split("/")[-1].split("-")[0]+".tgz")
    if dest.name == "qemu-efi-aarch64.deb":
        dest = Path(url.split("/")[-1])
    if not dest.exists():
        subprocess.run(["curl","-fsSL","--retry","2",url,"-o",dest],check=True)
    if hashlib.sha256(dest.read_bytes()).hexdigest()!=digest:
        raise ValueError(f"Checksum failed: {dest}")
    return dest

rows=(repo/"scripts/vm-packages.lock").read_text().splitlines()
with concurrent.futures.ThreadPoolExecutor(5) as pool:
    archives=list(pool.map(fetch,rows))
for directory in ["stage","apk"]:
    shutil.rmtree(directory,ignore_errors=True)
    Path(directory).mkdir()
for archive in archives:
    if archive.suffix==".deb":
        data=subprocess.check_output(["tar","xOf",archive,"data.tar.*"])
        if archive.name == "ovmf-generic.deb":
            subprocess.run(["tar","xf","-","-C","stage","./usr/share/OVMF/OVMF_VARS_4M.ms.fd",
                            "./usr/share/doc/ovmf-generic/copyright"],input=data,check=True)
        elif archive.name.startswith("qemu-efi-aarch64_"):
            # 2026.11 firmware faults on the Astra. Use the stable code
            # with the newer variable template containing Windows UEFI CA 2023.
            stable = "_2025." in archive.name
            name = "AAVMF_CODE.secboot.fd" if stable else "AAVMF_VARS.ms.fd"
            subprocess.run(["tar","xf","-","-C","stage","./usr/share/AAVMF/"+name,
                            "./usr/share/doc/qemu-efi-aarch64/copyright"],input=data,check=True)
            Path("stage/usr/share/doc/qemu-efi-aarch64/copyright").rename("stage/"+name+".copyright")
        else:
            subprocess.run(["tar","xf","-","--strip-components","5","-C","stage"],input=data,check=True)
    elif archive.name=="xterm.tgz":
        static=repo/"core/internal/webui/static/novnc/terminal"
        static.mkdir(parents=True,exist_ok=True)
        subprocess.run(["tar","xf",archive,"-C",static,"--strip-components","1","package/lib/xterm.js","package/css/xterm.css","package/LICENSE"],check=True)
    else:
        static=repo/"core/internal/webui/static/novnc"
        static.mkdir(exist_ok=True)
        subprocess.run(["tar","xf",archive,"-C",static,"--strip-components","1","package/core","package/vendor","package/LICENSE.txt","package/AUTHORS"],check=True)
sdk=Path(os.environ["ANDROID_HOME"])
elf=sorted(sdk.glob("ndk/*/toolchains/llvm/prebuilt/*/bin/llvm-readelf"))[-1]
u=Path("stage/usr")
out=Path("apk/lib/arm64-v8a")
out.mkdir(parents=True)
assets=Path("apk/assets/qemu")
assets.mkdir(parents=True)
seen={}
def bundle(p):
    if p.name in seen or p.name in ("libc.so","libdl.so","libm.so","liblog.so"):return
    if p.name=="libswtpm_libtpms.so": p=u/"lib/swtpm"/p.name
    name="libvm_"+p.name+".so"
    seen[p.name]=name
    shutil.copy(p,out/name)
    deps=subprocess.check_output([elf,"-d",p],text=True)
    for n in re.findall(r'NEEDED.*?\[(.*?)\]',deps):bundle(u/"lib"/n)
# This APK targets ARM64. The Intel system binaries only offer TCG here.
# The shared dashboard still supports Intel profiles on compatible hosts.
bundle(u/"bin"/"qemu-system-aarch64")
bundle(u/"bin"/"swtpm")
(assets/"links").write_text("".join(f"{k} {v}\n" for k,v in seen.items()))
for pattern in ["edk2-aarch64-code.fd","edk2-x86_64-code.fd","edk2-i386-vars.fd","edk2-arm-vars.fd","edk2-x86_64-secure-code.fd","edk2-licenses.txt","bios*.bin","kvmvapic.bin","vgabios*.bin","*.rom","keymaps/en-us"]:
    for p in (u/"share/qemu").glob(pattern):
        shutil.copy(p,assets/p.name)

for name in ["AAVMF_CODE.secboot.fd", "AAVMF_VARS.ms.fd"]:
    shutil.copy(u/"share/AAVMF"/name, assets/name)
    shutil.copy(Path("stage")/(name+".copyright"), assets/(name+".copyright"))

shutil.copy(u/"share/OVMF/OVMF_VARS_4M.ms.fd", assets/"OVMF_VARS_4M.ms.fd")
shutil.copy(u/"share/doc/ovmf-generic/copyright", assets/"ovmf-copyright.txt")
