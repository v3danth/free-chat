set -uo pipefail
$S/ab.sh $S/results/sockets2-ab.txt $S/src-knobs2 24000 1 1400 3 \
  "base@sudo sysctl -w net.ipv4.tcp_autocorking=1@" \
  "nagle@sudo sysctl -w net.ipv4.tcp_autocorking=1@SOCKET_NAGLE=true" \
  "autocork-off@sudo sysctl -w net.ipv4.tcp_autocorking=0@" \
  "defer-accept@sudo sysctl -w net.ipv4.tcp_autocorking=1@LISTEN_DEFER_ACCEPT=3s"
sudo sysctl -w net.ipv4.tcp_autocorking=1
cat $S/results/sockets2-ab.txt
