# CPU 性能与资源占用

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
