$S/ab.sh $S/results/sockets-ab.txt $S/src-knobs 24000 1 1400 3 \
  "base@true@" \
  "buffers@true@SOCKET_SEND_BUFFER=32768 SOCKET_RECV_BUFFER=4096" \
  "notsent@true@SOCKET_NOTSENT_LOWAT=16384" \
  "nokeepalive@true@SOCKET_KEEPALIVE=false"
cat $S/results/sockets-ab.txt
