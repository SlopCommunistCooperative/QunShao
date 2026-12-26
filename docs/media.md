# 图片识别

[gozxing](https://pkg.go.dev/github.com/makiuchi-d/gozxing/multi/qrcode) 在 Go 进程内解析二维码。识别器接受 JPEG 和 PNG，仅返回码内文本，不打开链接。单张图片最多 4 MiB、400 万像素，单边不超过 4096 像素。定位点超过 48 个时停止搜索，最多返回 8 个不同的二维码内容。模糊、反色、遮挡或尺寸过小均可能漏检。

## 启用中文 OCR

在运行机器人的环境中安装 [Tesseract](https://tesseract-ocr.github.io/tessdoc/Command-Line-Usage.html) 和语言包。以 Debian 或 Ubuntu 为例。

```sh
sudo apt-get install tesseract-ocr tesseract-ocr-chi-sim tesseract-ocr-eng
tesseract --list-langs
```

确认输出包含 `chi_sim` 和 `eng`。按[部署说明](../README.md)确认处理权限，将允许使用模型和 OCR 的群号填入 `ML_CHAT_IDS`，设置 `OCR_LANG=chi_sim` 后重启。留空 `OCR_LANG` 即关闭文字识别。自行安装的语言包可通过 `TESSDATA_PREFIX` 指定目录。

机器人通过标准输入传递灰度像素，不向子进程传递 Bot 令牌。每张图启动一次 Tesseract，限制为一个 OpenMP 线程、3 秒和 16 KiB 输出。OCR 失败时仍保留已解析的二维码。低配主机出现消息积压时可先关闭 OCR。

## 复测

```sh
go test ./internal/media
RUN_OCR_TEST=1 go test -count=1 -v -run TestChineseOCR ./internal/media
```

第二条命令使用本机的 `chi_sim+eng` 语言包和仓库内的合成海报，检查能否读出“扫码进群 免费领取红包”。本次测试中第二行“兼职刷单 日赚千元”误识别为英文。不同字体、语言包和排版会影响结果。请结合其他证据复核。

## 两台 Linux 主机复测

用发行版的 Tesseract 和语言包运行 `OCR_LANG=chi_sim ./adbot -image internal/media/testdata/poster.png`。Debian 13 的 5.5.0 和 Ubuntu 24.04 的 5.3.4 均读出两行，返回 `delete` 建议。改为 `chi_sim+eng` 时，第二行均误读为英文，返回 `review`。这是同一张清晰海报的对照，无法推断其他字体和截图的识别率。中文为主的群可先使用 `chi_sim`，有中英混排需求时再比较语言组合。
