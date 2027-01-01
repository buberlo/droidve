// Compile-only Android 16 System API declarations. Never package these classes.
package android.system.virtualmachine;
public class VirtualMachine implements AutoCloseable {
 public native android.os.ParcelFileDescriptor connectVsock(long port) throws Exception;
 public native void run() throws Exception;
 public native void close();
 public native void setCallback(java.util.concurrent.Executor executor, VirtualMachineCallback callback);
}
