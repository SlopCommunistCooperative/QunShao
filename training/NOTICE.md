# 语料来源与许可

- [SMS Spam Collection](https://doi.org/10.24432/C5CC84)，© Tiago A. Almeida、José María Gómez Hidalgo，UCI Machine Learning Repository。[数据页](https://archive.ics.uci.edu/dataset/228/sms+spam+collection) 标明 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。训练管线将数字置零，清理、去重、划分并训练权重。仓库不附原始短信。
- [Tatoeba](https://tatoeba.org/en/downloads) 贡献者发布的普通话例句使用 [CC BY 2.0 FR](https://creativecommons.org/licenses/by/2.0/fr/)。[tatoeba.tsv](tatoeba.tsv) 是从 [2026-12-19 导出文件](https://downloads.tatoeba.org/exports/per_language/cmn/cmn_sentences_detailed.tsv.bz2) 筛选并重新排序的子集，保留原句、编号和贡献者用户名。第一列编号可以替换 https://tatoeba.org/en/sentences/show/385471 末尾的数字查看对应页面。原文件 SHA-256 为 `7e80ae8132ad6891a9c4e5effeee88003d28597da9902618827200a499433d4b`。训练时将这些句子作为普通文本弱标签，另做标准化、去重和切分。
- 合成模板与独立挑战样本由本项目编写。目标字符串仅用于离线测试。请勿访问或联系任何示例目标。

分发模型时请保留本说明与 Tatoeba 署名清单。引用不意味着来源方认可本项目。
