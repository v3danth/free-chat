set -uo pipefail
thp=/sys/kernel/mm/transparent_hugepage/enabled
old="echo madvise | sudo tee $thp; sudo sysctl -w net.ipv4.tcp_autocorking=1"
new="echo always | sudo tee $thp; sudo sysctl -w net.ipv4.tcp_autocorking=0"
$S/ab.sh $S/results/all1-ab.txt $S/src-knobs2 24000 1 1400 3 \
  "before@$old@" \
  "all@$new@@$S/src-all" \
  "all-ring@$new@SEND_MODE=ring@$S/src-all"
echo madvise | sudo tee $thp
sudo sysctl -w net.ipv4.tcp_autocorking=1
cat $S/results/all1-ab.txt
