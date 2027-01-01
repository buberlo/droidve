// Compile-only Android 16 AVF declarations. Availability is checked by the platform.
package android.system.virtualmachine;
public final class VirtualMachineCustomImageConfig {
    public static final class Disk {
        public static native Disk RODisk(String imagePath);
    }
    public static final class Builder {
        public Builder() {}
        public native Builder setName(String name);
        public native Builder setKernelPath(String path);
        public native Builder setInitrdPath(String path);
        public native Builder setBootloaderPath(String path);
        public native Builder addDisk(Disk disk);
        public native VirtualMachineCustomImageConfig build();
    }
}
