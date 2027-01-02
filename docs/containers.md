# Containers

[Documentation](README.md) · [Guest environments](guests.md) · [Roadmap](roadmap-guest-runtimes.md)

Containers are a separate area from the App Store and from Linux guests. Open **Containers** in the inventory. The Android dashboard uses the same web view.

## What this area does

The controller exposes a Containers API on each worker:

* list backends
* pull or import an image
* run, start, stop and remove a container
* read logs
* create volumes
* apply a small Compose file

The default backend is **DroidVE userspace**. It unpacks an image and starts the command under the worker identity. It does not create kernel namespaces. Treat every image as trusted.

If `docker` or `podman` is installed on a Linux worker, those backends become available. Podroid, Rosetta and Linxr are separate module processes. See [Separate container modules](container-modules.md). They stay unavailable until their socket answers and the required guest kernel is present.

## Use

1. Select the worker.
2. Pull an image reference such as `alpine:3.21`, or import a local tar archive by absolute path on that worker.
3. Run a container with a name, image and optional command, port mapping and volume.
4. Read logs, then stop and remove the container.

Compose accepts `services`, `image`, `command`, `environment`, `ports` and `volumes`. `build` is rejected.

## Device testing

The control plane and userspace runner are covered by host unit tests. Android process lifetime, storage and published ports still need an Astra run. This page does not claim that result.
