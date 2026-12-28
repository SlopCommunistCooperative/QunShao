# 语料来源与许可

- [SMS Spam Collection](https://doi.org/10.24432/C5CC84)，© Tiago A. Almeida、José María Gómez Hidalgo，UCI Machine Learning Repository。[数据页](https://archive.ics.uci.edu/dataset/228/sms+spam+collection) 标明 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。训练管线将数字置零，清理、去重、划分并训练权重。仓库不附原始短信。
- [Tatoeba](https://tatoeba.org/en/downloads) 贡献者发布的普通话例句使用 [CC BY 2.0 FR](https://creativecommons.org/licenses/by/2.0/fr/)。[tatoeba.tsv](tatoeba.tsv) 是从 [2026-12-19 导出文件](https://downloads.tatoeba.org/exports/per_language/cmn/cmn_sentences_detailed.tsv.bz2) 筛选并重新排序的子集，保留原句、编号和贡献者用户名。第一列编号可以替换 https://tatoeba.org/en/sentences/show/385471 末尾的数字查看对应页面。原文件 SHA-256 为 `7e80ae8132ad6891a9c4e5effeee88003d28597da9902618827200a499433d4b`。训练时将这些句子作为普通文本弱标签，另做标准化、去重和切分。
- [MASSIVE 1.1](https://huggingface.co/datasets/AmazonScience/massive)，© Amazon.com Inc. or its affiliates，采用 [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。[原始归档](https://amazon-massive-nlu-dataset.s3.amazonaws.com/amazon-massive-dataset-1.1.tar.gz)根目录的 `1.1/LICENSE` 随包提供。取七类助手请求，同一编号只保留中文大陆或台湾地区的一种译文。作为弱负例，沿用原训练和测试分区。
- [Multilingual Elder Safety Messages](https://huggingface.co/datasets/vanila434/multilingual-elder-safety-msgs/tree/b800377502098c8aa851e5c91eb8ff85848b4d21)，© 2026 Vania 及贡献者，[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。仅读取人工构造情景的 `training_rows.csv` 与 `holdout_rows.csv`。保留含汉字、明确标为 scam 或 safe 的文本、分类和子类型，排除模糊标签及解答。
- [YouTube Spam Collection](https://doi.org/10.24432/C58885)，T. C. Alberto、J. V. Lochter，UCI Machine Learning Repository，2015，[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。按视频分组，跳过与留出视频作者重名的训练评论，不导出作者、日期或评论编号。以英文为主，用于补充短评论推广场景。
- 上述三份新增短文本在本地清理标记、网址、账号和数字，按特征去重后训练或评估。固定版本、下载地址和 SHA-256 见 [community.py](community.py)。未将数据集原件纳入仓库，数据集各自的许可不受本项目源码许可限制。
- [Matters Spam Research Subset, Matters Lab](https://huggingface.co/datasets/thematters/matters-spam-research/tree/422ce11485dbd0f8f8512dd3392bcfbc4f44848b)，2026，[CC BY 4.0](https://creativecommons.org/licenses/by/4.0/)。仅用于可选的整篇文章评估，不参与训练或模型发布。
- 合成模板与独立挑战样本由本项目编写。[成对训练样本](context_samples.py)涵盖 22 类语境。[回归样本](stress_cases.py)和[独立编写的验收消息](context_holdout.jsonl)仅供评估和规则核验，未加入模型训练。目标字符串仅用于离线测试。请勿访问或联系任何示例目标。

分发模型时请保留本说明与 Tatoeba 署名清单。引用不意味着来源方认可本项目。
