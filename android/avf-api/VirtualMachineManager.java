// Compile-only Android 16 System API declarations. Never package these classes.
package android.system.virtualmachine;
public class VirtualMachineManager {
 public native int getCapabilities();
 public native VirtualMachine create(String name, VirtualMachineConfig config) throws Exception;
 public native void delete(String name) throws Exception;
}
