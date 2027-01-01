// Compile-only Android 16 System API declarations. Never package these classes.
package android.system.virtualmachine;
public class VirtualMachineConfig {
 public static class Builder {
  public Builder(android.content.Context context) {}
 public native Builder setCustomImageConfig(VirtualMachineCustomImageConfig config);
  public native Builder setPayloadBinaryName(String name);
  public native Builder setMemoryBytes(long size);
  public native Builder setEncryptedStorageBytes(long size);
  public native Builder setProtectedVm(boolean value);
  public native VirtualMachineConfig build();
 }
}
