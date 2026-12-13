set -uo pipefail
thp=/sys/kernel/mm/transparent_hugepage/enabled
new="echo always | sudo tee $thp; sudo sysctl -w net.ipv4.tcp_autocorking=0"
$S/ab.sh $S/results/allplus-ab.txt $S/src-all 24000 1 1400 3 \
  "all@$new@" \
  "all-plus@$new@SOCKET_NOTSENT_LOWAT=16384 SOCKET_KEEPALIVE=false LISTEN_DEFER_ACCEPT=3s SOCKET_SEND_BUFFER=32768 SOCKET_RECV_BUFFER=4096" \
  "all-plus-ring@$new@SEND_MODE=ring SOCKET_NOTSENT_LOWAT=16384 SOCKET_KEEPALIVE=false LISTEN_DEFER_ACCEPT=3s SOCKET_SEND_BUFFER=32768 SOCKET_RECV_BUFFER=4096"
echo madvise | sudo tee $thp
sudo sysctl -w net.ipv4.tcp_autocorking=1
cat $S/results/allplus-ab.txt
