package protocol

const DroidXImage = "https://github.com/ecooxai/droidx/releases/download/v0.1-beta/rootfs-arm64.img.zst"
const DroidXSHA = "7a6a7837b7ecab92d469216c5a31ca14d05cd7778d176c1de31f7ea2cf8764dc"

func DroidX() ApplianceManifest {
	a := linuxShell("droidx", "DroidX · Arch Linux", "0.1-beta", DroidXImage, DroidXSHA)
	a.Metadata.Description = "Experimental ARM64 User-Mode Linux kernel. Downloads a 316 MiB Arch disk. Graphical desktop, terminal and optional Wine for Windows ARM64 applications. Optional outbound web access. No KVM or GPU acceleration. Use trusted data."
	a.Runtime.Base = "uml-arm64"
	a.Start = ApplianceStart{Command: []string{"droidx-uml"}}
	a.Resources.MemoryTargetMiB = 1024
	a.Requirements.MinRAMMiB = 4096
	a.License = ApplianceLicense{Image: "Upstream Arch packages", Notes: "Separate GPLv2 Linux kernel. Guest packages retain their own licenses."}
	return a
}
