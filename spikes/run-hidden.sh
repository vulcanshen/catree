#!/bin/sh
# Runs the spike with its window moved to the AeroSpace workspace
# "catree-test", then gives the focus back to the window that had it.
prev=$(aerospace list-windows --focused --format "%{window-id}")
"$@" &
pid=$!
for i in $(seq 1 100); do
  id=$(aerospace list-windows --all --format "%{window-id} %{app-pid}" | awk -v p=$pid "\$2==p{print \$1}")
  [ -n "$id" ] && break
  sleep 0.05
done
[ -n "$id" ] && aerospace move-node-to-workspace --window-id "$id" catree-test
[ -n "$prev" ] && aerospace focus --window-id "$prev"
wait $pid
