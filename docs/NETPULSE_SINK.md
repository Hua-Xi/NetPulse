# 自建 NetPulse 配对诊断接收端

`netpulse-sink` 是适用于 Linux 的静态 Go 命令。电脑和工程宝可通过 TCP 口令握手确认对端可达，观察配对过程的往返耗时。一次握手仅短暂占用一个连接。实网诊断结果反映所选路径当时的连通性和延迟。容量页面的离线模拟可单独演示阶梯与熔断。

## 启动接收端

根据服务器 CPU 选择 amd64 或 arm64 二进制，将其保存为 `netpulse-sink`。下例适用于 Bash，交互输入共享口令。两端使用相同口令，长度为 6 至 128 字节，不含空白或控制字符。自建云服务器宜使用长随机口令。

```bash
chmod +x ./netpulse-sink
read -rs -p '输入共享口令：' NETPULSE_SINK_TOKEN
echo
export NETPULSE_SINK_TOKEN
./netpulse-sink -listen 0.0.0.0 -base-port 19100 -ports 8 -max-conns 16
unset NETPULSE_SINK_TOKEN
```

也支持 `-token` 参数。默认监听回环地址。指定网卡 IPv4 可仅监听该地址。示例用到 TCP 19100 至 19107，需在云安全组和主机防火墙中允许测试端访问这些端口。测试端填写服务器可达 IPv4 或域名、首端口、端口数和共享口令。局域网测路由路径时，请让两端位于路由器两侧。位于同一二层网络时，握手可能直接通过交换机完成。

启动信息会显示当前进程文件描述符软硬上限。每个未完成的握手都有截止时间。参数 `-max-conns` 接受 1 至 20000，实际同时处理的握手上限取该值和 32 中较小者，默认 16。按 Ctrl+C 或发送 SIGTERM 可关闭接收端并释放端口。命令可使用同一份桌面源码重建。

```bash
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o netpulse-sink ./cmd/netpulse-sink
```

## 读取现场 Linux 路由器会话表

在实际承担转发的 Linux 路由器相应网络命名空间运行以下命令。此模式只读取一次内核计数，完成后立即退出，无需口令。

```bash
./netpulse-sink -read-conntrack
```

命令读取 `/proc/sys/net/netfilter/nf_conntrack_count` 与 `nf_conntrack_max`，显示内核表上限、已用、剩余和余量占比。两次读取之间计数可能变化。已用数包含本机跟踪的 NAT 及其他连接。云主机上的数字仅反映云主机本身，运营商 CGNAT 占用需要运营商设备侧的计数或遥测数据。设备启用硬件加速时，可对照设备管理页面核对两者统计范围。
