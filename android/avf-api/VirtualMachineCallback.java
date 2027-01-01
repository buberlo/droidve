// Compile-only Android 16 System API declarations. Never package these classes.
package android.system.virtualmachine;
public interface VirtualMachineCallback {
 void onError(VirtualMachine machine, int code, String message);
 void onPayloadStarted(VirtualMachine machine);
 void onPayloadReady(VirtualMachine machine);
 void onPayloadFinished(VirtualMachine machine, int code);
 void onStopped(VirtualMachine machine, int reason);
}
