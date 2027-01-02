# Wayland and X11 session path

[Guest environments](guests.md)

Phone shells, Flatpak windows and other desktop guests need a compositor. This path follows the TAWC shape: a Wayland compositor, with X11 available when an X display is present. Oronix was not chosen for this step because it is a full alternate runtime, GPU stack and window system, which is a larger port than the display bridge these guests need.

`GET /api/v1/sessions` reports Phosh, Plasma Mobile, Flatpak and X11 profiles. A profile stays unavailable until `DROIDVE_WAYLAND_SOCKET` or `$XDG_RUNTIME_DIR/wayland-0` exists. X11 is available when `/tmp/.X11-unix/X0` exists.

The Store adds experimental Debian entries for Phosh, Plasma Mobile and Flatpak. They use the existing Debian base. They do not bundle TAWC, Oronix, Phosh or Flathub applications.

## Device testing

Socket detection is covered by host tests. Drawing Phosh, Plasma Mobile or a Flatpak window on the REDMAGIC Astra still needs a compositor build and a device run.
