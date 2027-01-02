# DroidVE visual guide

These diagrams describe the [0.9.11 source snapshot](https://github.com/buberlo/droidve/tree/7e8a566006676103308a413806ae5598d59ca89a) used while preparing the published preview. GitHub displays the static previews below. For an interactive diagram, open its HTML link, choose **Download raw file** and open the saved file in a browser. Select a component to follow its references to the pinned source.

## Feature map

Start with the task you want to perform. The Store branch groups representative workloads. See the [complete catalogue](../catalogue.md) for all 26 entries, the additional DroidX desktop and device limitations.

![Four main activities on a DroidVE server](features.png)

[Interactive feature map](features.html) · [Editable source](features.json)

## Server architecture

The browser is optional after setup. In combined mode the tablet runs both the controller and worker. The worker initiates the connection to the controller. **Guest RPC** shows a command traveling back to the worker over that connection. The image server is a controller function. The diagram focuses on controller-provided Linux images and omits external registries.

![Management clients, controller state, worker, Linux runtime and guest files](architecture.png)

[Interactive architecture](architecture.html) · [Editable source](architecture.json) · [Operating guide](../operations.md)

## Linux deployment

Read from top to bottom. Creating a guest and starting its process are distinct steps. When creation succeeds and startup fails, the response can contain an instance and a `start_error`. Check the recorded task and existing guest before retrying. Even after a successful start, verify a real application operation.

![Create and start a Linux service through the controller and Android worker](deployment.png)

[Interactive sequence](deployment.html) · [Editable source](deployment.json) · [Persistence check](../operations.md#prove-that-data-survives)

## Maintain these diagrams

Generated with [Archify 3.5.0](https://github.com/tt-a1i/archify/tree/8eac8a23ad43c1747da7ded807f40b9cecac1c3a). The embedded viewer has its own [notices](licenses/NOTICE), [Apache license](licenses/LICENSE), [historical MIT terms](licenses/LICENSE-MIT) and [third-party notices](licenses/THIRD_PARTY_NOTICES.md).

Edit the JSON and update the repository revision and line references together. With Node and a local Archify checkout, set `ARCHIFY` to the absolute path of `archify/bin/archify.mjs`. From the matching DroidVE checkout run the following in a clean output directory.

```sh
root=$(git rev-parse --show-toplevel)
work=$(mktemp -d)
cp "$root"/docs/diagrams/*.json "$work/"
cd "$work"
for pair in features:tree architecture:architecture deployment:sequence; do
  name=${pair%:*}
  node "$ARCHIFY" finalize "${pair#*:}" "$name.json" "$name.html" \
    --repo-root "$root" --quality showcase --json || exit 1
done
```

Review each result in a browser. Capture the full diagram including the legend at double resolution. Replace the matching HTML and PNG together. Keep machine-specific receipts outside the repository.
