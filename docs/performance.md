# CPU 性能与资源占用

## Linux VPS 实测

两台主机均使用同一 Linux amd64 静态程序，程序 SHA-256 为 `188b15f9edba31ddfe65a8976f36bf1bf5b2ceb1a29f15e016ead3acec42f5da`。每台设置 `GOMAXPROCS=1`，独立启动 5 次，每次回放 8,000 条合成事件，逐条核对动作。两台共 80,000 次判定，错误 0 次。

|主机|配置|每轮耗时中位数与范围|进程峰值 RSS 中位数与范围|
|---|---|---|---|
|[Debian 13](bench-debian.txt)|2 vCPU，3,915 MiB，Xeon E3-12xx v2|0.939 秒，0.814 至 0.974 秒|13.84 MiB，13.58 至 15.84 MiB|
|[Ubuntu 24.04](bench-ubuntu.txt)|2 vCPU，2,468 MiB，Xeon Gold 6152|0.62 秒，0.59 至 0.63 秒|12.00 MiB，11.88 至 12.45 MiB|

Debian 无 GNU time，每 20 毫秒采样 `/proc` 的 VmHWM，可能低估瞬时峰值，耗时包含采样等待。Ubuntu 使用 GNU time，输出已去掉临时路径中的随机部分。两机计量方法不同，不用来比较发行版快慢。测试覆盖启动、模型载入、顺序判定及 JSON 读写，不含 Telegram 网络、图片和 OCR。不能把短文本进程峰值作为完整服务的内存上限。

在独立临时目录用发行版软件包解压测试了[图片识别](media.md)。两机均以临时路径替换服务配置的可执行文件、工作目录和环境文件后通过 `systemd-analyze verify --man=no`。未安装常驻服务，未连接 Telegram。测试后核对临时目录、进程和安装路径，未留下测试实例。

## 本机单核

Apple M1，8 核，macOS arm64，Go 1.26.1。设置 `GOMAXPROCS=1`，开始时 1 分钟平均负载 3.62。每项运行 5 次。测量离线 CPU 成本和进程内存，未模拟 Telegram 网络等待。不能按此估算群吞吐上限。

|项目|中位数|范围|每次分配|
|---|---:|---:|---:|
|短消息模型评分|2.765 µs|2.763 至 2.805 µs|约 993 B|
|短消息混合判定|103.161 µs|102.233 至 103.972 µs|5,364 B|
|单张 256 × 256 PNG 二维码|548.842 µs|547.120 至 548.917 µs|208,712 B|
|启动程序并回放 8,000 条事件|0.27 秒|0.27 至 0.67 秒|峰值 RSS 中位数 14.70 MiB|

每轮回放从文件读入 1,000 组[八步样例](../examples/replay.jsonl)，组间跨过行为窗口，输出 JSON 到磁盘。含模型加载、文本、昵称、编辑、协同目标和复犯判断。逐行检查操作，5 轮各 8,000 条，错误均为 0。峰值 RSS 范围 14.58 至 14.81 MiB。首轮墙钟 0.67 秒，CPU 只占 0.31 秒，不能将差额归为推理时间。

混合判定基准轮换 200 个账号、积累至 512 条历史，输入覆盖正常链接、资料广告、正文广告及反诈提醒。回放只有短历史，因此两项不可直接相除。评分基准仅处理单段，约为上述混合判定单次耗时的 2.7%。独立采样中 `regexp.(*Regexp).tryBacktrack` 含子调用占 54.17%，主要成本在规则匹配。二维码基准实际核验结果，不含下载或 OCR。大图和 Tesseract 子进程会额外占用内存。单进程顺序处理图片，积压超过 120 秒的更新会跳过。

## 复测

```sh
./scripts/benchmark.sh
go test -cpu=1 -run '^$' -bench BenchmarkJudge -benchtime=1s -cpuprofile=data/guard.prof ./internal/guard
go tool pprof -top data/guard.prof
```

完整脚本要求 Go 和 awk。Linux 发布包解压后在 adbot 目录运行 `./scripts/replay-benchmark.sh`，无需 Go、Python、令牌或网络。优先用 GNU time，缺失时每 20 毫秒读取一次进程的 VmHWM，采样结果可能偏低。本机[五轮结果](bench-macos.txt)与[单独采样](profile-macos.txt)分开保存。
