# Remaining guest sessions

[User-supplied media](user-media.md)

`GET /api/v1/guest-sessions` lists WinDroid, FnPocket, EKA2L1, Mini vMac, user QEMU images, Winlator and DroidDeck.

Sessions that need proprietary media stay blocked until that media is imported. Vectras-style QEMU boot also stays blocked when KVM is missing. Software CPU emulation is not used.

None of these runtimes is packaged in this change. The endpoint records the gate so a later module can start only after media, license and Astra checks pass.

Omdroid, Twoyi and Sailfish are not listed.
