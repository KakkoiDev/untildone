| model                          |       size |     params | backend    | threads |            test |                  t/s |
| ------------------------------ | ---------: | ---------: | ---------- | ------: | --------------: | -------------------: |
| qwen35 4B Q4_K - Medium        |   2.58 GiB |     4.33 B | CPU        |       4 |           pp512 |         60.43 ± 0.76 |
| qwen35 4B Q4_K - Medium        |   2.58 GiB |     4.33 B | CPU        |       4 |           tg128 |          5.47 ± 0.42 |
| qwen35 4B Q8_0                 |   4.28 GiB |     4.33 B | CPU        |       4 |           pp512 |         46.19 ± 1.94 |
| qwen35 4B Q8_0                 |   4.28 GiB |     4.33 B | CPU        |       4 |           tg128 |          4.34 ± 0.34 |
| qwen35moe ?B Q4_K - Medium     |   2.72 GiB |     4.21 B | CPU        |       4 |           pp512 |         30.68 ± 0.25 |
| qwen35moe ?B Q4_K - Medium     |   2.72 GiB |     4.21 B | CPU        |       4 |           tg128 |          5.24 ± 0.07 |
| qwen35moe ?B Q4_K - Medium     |   2.72 GiB |     4.21 B | CPU        |       4 |           pp512 |         62.44 ± 0.50 |
| qwen35moe ?B Q4_K - Medium     |   2.72 GiB |     4.21 B | CPU        |       4 |           tg128 |          6.55 ± 0.95 |
| qwen35 4B Q4_K - Medium        |   2.58 GiB |     4.33 B | CPU        |       4 |           pp512 |         55.89 ± 0.79 |
| qwen35 4B Q4_K - Medium        |   2.58 GiB |     4.33 B | CPU        |       4 |           tg128 |          5.05 ± 0.52 |

build: 237d044 (1)

[exited with code 0]
