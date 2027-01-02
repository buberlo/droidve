# Optional AGPL modules

[User-supplied media](user-media.md) · [Roadmap](roadmap-guest-runtimes.md)

DroidVE stays GPL-3.0. Droidmony and Appine are optional separate processes.

| Module | License | Needs |
| --- | --- | --- |
| Droidmony | AGPL-3.0 | Imported HarmonyOS firmware and a module socket at `<data>/modules/droidmony.sock` |
| Appine | AGPL-3.0-or-later | A module socket at `<data>/modules/appine.sock` |

`GET /api/v1/modules` reports whether each socket answers. `POST /api/v1/modules/{id}/start` asks that process to start. DroidVE does not link the module code.

Each module must ship its own corresponding source and handle AGPL network-source obligations for users who interact with that module over a network.

## Device testing

Socket detection is covered by host tests. Booting HarmonyOS or an Appine session on the REDMAGIC Astra is unverified. The module binaries are not packaged in this change.
