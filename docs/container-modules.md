# Separate container modules

[Containers](containers.md) · [Roadmap](roadmap-guest-runtimes.md)

DroidVE stays GPL-3.0. Rosetta, Appine and Droidmony are AGPL. Podroid is GPL-2.0-only. Those engines run only as separate processes. DroidVE talks to them over a Unix socket and does not link their code.

## Socket

The worker looks for:

* `DROIDVE_MODULE_<ID>_SOCKET`, or
* `<worker-data>/containers/modules/<id>.sock`

`<id>` is `rosetta`, `podroid`, `linxr` or `appine`.

Each request is one JSON object:

```json
{"protocol":"droidve-container-module/v1","method":"run","params":{"name":"web","image":"alpine:3.21"}}
```

The module replies with `{"result":...}` or `{"error":"..."}`. Methods match the Containers backend: `info`, `pull`, `images`, `run`, `list`, `start`, `stop`, `remove`, `logs`, `volumes`, `create_volume`.

## Detection

* Rosetta becomes available only when its module socket answers. The engine is not packaged.
* Podroid also needs KVM or the packaged UML kernel. The tested Astra has no KVM, so the UML path needs a device run.
* Linxr/k3s needs cgroup v2 or the packaged UML kernel. `docs/uml-kernel/ldroid.config` enables cgroups, memory cgroups and cpusets. k3s itself is not packaged.

A missing module stays listed as unavailable. That is the expected state until the separate process is installed and tested on the Astra.

## Source offer

Each module keeps its own corresponding source and, for AGPL modules, its own network-source offer. DroidVE's GPL-3.0 source offer does not replace that module offer.
