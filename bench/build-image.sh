#!/usr/bin/env bash
set -euo pipefail

bench_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root_dir="$(cd "$bench_dir/.." && pwd)"
image="${BAVIX_IMAGE:-gripmock-bench:local}"
version="${BENCH_VERSION:-dev}"
builder_image="${BENCH_BUILDER_IMAGE:-}"
bin_dir="$bench_dir/bin"

mkdir -p "$bin_dir"
build_args=(--load --platform linux/amd64 --build-arg "version=$version" --build-arg cgo=0)
if [[ -n "$builder_image" ]]; then
	build_args+=(--build-arg "BUILDER_IMAGE=$builder_image")
fi
docker buildx build "${build_args[@]}" -t "$image" -f "$root_dir/Dockerfile" "$root_dir"

cid="$(docker create "$image")"
cleanup() {
	docker rm "$cid" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker cp "$cid:/usr/local/bin/gripmock" "$bin_dir/gripmock"
docker rm "$cid" >/dev/null
trap - EXIT

(
	cd "$bench_dir"
	CGO_ENABLED=0 go build -o "$bin_dir/gripmock-bench-gen" .
	CGO_ENABLED=0 go build -o "$bin_dir/gripmock-bench-ready" ./readiness
)
