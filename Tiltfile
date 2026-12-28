# Live update of Go services in the kind cluster; run it with `make kind-dev`.
# Why Tilt: docs/adr/0013-four-test-tiers-with-the-inner-loop-on-one-machine.md
allow_k8s_contexts('kind-tada')
analytics_settings(enable=False)
version_settings(check_updates=False)  # the version is pinned in tools.mk

def go_service(name, package, manifest, port_forward):
    """Compile on the host, copy the binary into the running pod, restart it there."""
    out = 'bin/live/' + name
    local_resource(
        name + '-compile',
        'CGO_ENABLED=0 GOOS=linux go build -buildvcs=false -o %s/service %s' % (out, package),
        deps=['go.mod', 'go.sum', 'internal', package],
        ignore=['**/*_test.go'],
        labels=['compile'],
    )
    docker_build(
        name,
        out,
        dockerfile='dev/live/kind.Dockerfile',
        live_update=[
            sync(out + '/service', '/app/service'),
            run('date >/app/.restart'),
        ],
    )
    k8s_yaml(manifest)
    k8s_resource(name, port_forwards=port_forward, resource_deps=[name + '-compile'])

# Host ports come from dev/doctor/ports.go.
go_service('sample', './dev/sample', 'dev/sample/kind.yaml', '8085:8080')
