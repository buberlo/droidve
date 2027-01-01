package controller

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// Provide only the Windows PE phase. Never embed credentials, keys or
// license acceptance. The installer asks for the edition and OOBE settings.
func prepareWindows(dir string, m machine) error {
	if m.Storage != "" || !m.Auto || (m.Windows != "10" && m.Windows != "11") || !m.UEFI {
		return fmt.Errorf("Windows setup requires a new internal UEFI disk")
	}
	arch := "amd64"
	if m.Arch == "aarch64" {
		arch = "arm64"
	}
	folder := filepath.Join(dir, "answers")
	if err := os.Mkdir(folder, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(folder, "Autounattend.xml"), []byte(fmt.Sprintf(windowsPE, arch)), 0600)
}

func checkBlank(dir string, m machine) error {
	info, err := os.Lstat(filepath.Join(dir, "disk.raw"))
	if err != nil {
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if m.Storage != "" || !info.Mode().IsRegular() || !ok || st.Blocks != 0 || st.Nlink != 1 || info.Size() != int64(m.Disk)<<30 {
		return fmt.Errorf("automatic setup requires a new blank internal disk")
	}
	return nil
}

const windowsPE = `<?xml version="1.0" encoding="utf-8"?>
<unattend xmlns="urn:schemas-microsoft-com:unattend" xmlns:wcm="http://schemas.microsoft.com/WMIConfig/2002/State">
 <settings pass="windowsPE">
  <component name="Microsoft-Windows-Setup" processorArchitecture="%s" publicKeyToken="31bf3856ad364e35" language="neutral" versionScope="nonSxS">
   <DiskConfiguration>
    <Disk wcm:action="add">
     <DiskID>0</DiskID><WillWipeDisk>false</WillWipeDisk>
     <CreatePartitions>
      <CreatePartition wcm:action="add"><Order>1</Order><Type>EFI</Type><Size>300</Size></CreatePartition>
      <CreatePartition wcm:action="add"><Order>2</Order><Type>MSR</Type><Size>16</Size></CreatePartition>
      <CreatePartition wcm:action="add"><Order>3</Order><Type>Primary</Type><Extend>true</Extend></CreatePartition>
     </CreatePartitions>
     <ModifyPartitions>
      <ModifyPartition wcm:action="add"><Order>1</Order><PartitionID>1</PartitionID><Format>FAT32</Format><Label>System</Label></ModifyPartition>
      <ModifyPartition wcm:action="add"><Order>2</Order><PartitionID>3</PartitionID><Format>NTFS</Format><Label>Windows</Label><Letter>C</Letter></ModifyPartition>
     </ModifyPartitions>
    </Disk>
    <WillShowUI>OnError</WillShowUI>
   </DiskConfiguration>
   <ImageInstall><OSImage><InstallTo><DiskID>0</DiskID><PartitionID>3</PartitionID></InstallTo><WillShowUI>OnError</WillShowUI></OSImage></ImageInstall>
  </component>
 </settings>
</unattend>`
