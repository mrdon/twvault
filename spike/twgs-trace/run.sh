#!/bin/bash
# Run TWGS 2.20b under Wine with relay tracing, drive it, and collect the trace.
#   spike/twgs-trace/run.sh OUTDIR [phases...]
# Uses a throwaway container from twx/twgs:latest; the image is not modified.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
out=$(realpath -m "${1:?outdir}"); shift
mkdir -p "$out"
: > "$out/phases.txt"
name=twgs-trace-$$

# SNOOP_INCLUDE (e.g. "twgsgate") limits Wine's +snoop channel, which traces
# calls into native DLLs; +relay only sees Wine's built-in ones.
pre=true
if [ -n "${SNOOP_INCLUDE:-}" ]; then
  pre="WINEDEBUG=-all wine reg add 'HKCU\\Software\\Wine\\Debug' /v SnoopInclude /t REG_SZ /d '$SNOOP_INCLUDE' /f && WINEDEBUG=-all wineserver -w"
fi
docker run -d --name "$name" --network none \
  -e WINEDEBUG="${WINEDEBUG:-+pid,+tid,+relay,+seh,+loaddll,+process}" \
  -v "$here:/spike:ro" -v "$out:/out" \
  --entrypoint /usr/bin/tini \
  twx/twgs:latest -- bash -c "$pre && exec /opt/twgs/twgs-entrypoint.sh" >/dev/null
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT

for _ in $(seq 1 600); do
  docker exec "$name" test -e /tmp/twgs.ready && break
  sleep 1
done
docker exec "$name" test -e /tmp/twgs.ready || { echo "TWGS never became ready"; docker logs "$name" | tail; exit 1; }
echo "TWGS ready"

docker exec "$name" python3 /spike/drive.py "$@" | tee "$out/drive.log"

docker exec "$name" /opt/twgs/twgs-stop.sh || true
docker cp "$name:/tmp/twgs.log" "$out/trace.log"
ls -la "$out"
