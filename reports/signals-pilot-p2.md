# Signals 试点 P2 验证记录

## 新基线复验

macOS arm64，Go 1.27.2，应用 `44d536fa`，Tango `36c7c1d6`。发布版和 `tango_dev` 的 build、vet 均通过。两套离屏全量均为 58 包通过、14 包跳过或无用例、1 包失败。唯一失败仍是 `TestPPTDropdownInventory` 的「形状填充」下拉。

开发版绘制影子从 P1c 的 1,597 条降为 0。纯度、布局影子、钩子顺序和 Post 诊断均为 0。两条三轮级联仍来自 `TestAIPDFLongDocument` 和 `TestAIPDFAnswerLinksAndExport`，两项断言通过。

## macOS 离屏对照

A 为一页办公 `49a97112` 配 Tango `v0.8.3`。B 为 `4a29aeb` 配 Tango `36c7c1d6`。`4a29aeb` 在 PPTX 打字计时前通知 Shell 编辑状态已变化，定向基准及 `TestPPTStageTypingAndTab` 均通过。四种格式各完成五对 AB/BA。

| 格式 | 100 帧滚动 P50 | Ctrl+滚轮缩放 P50 | 打字 P50 |
|---|---:|---:|---:|
| DOCX | +66.28% | +108.18% | +29.05% |
| XLSX | +67.13% | +106.89% | +14.64% |
| PPTX | −6.67% | −0.79% | −6.47% |
| PDF | +10.80% | +26.86% | — |

PPTX 首次视图 P50 上升 7.24%，插桩的最大被测增量在构建。PDF 滚动和缩放的最大被测增量在显示列表生成。DOCX、XLSX 滚动和缩放的最大增量在已测各段以外的帧内工作，显示列表也上升。该轮无法再区分帧内其余的输入分派、损伤处理、无障碍更新和回调。3% 停点触发，本轮止于 P2。

[完整报告和原始结果索引](/Users/admin/min/outputs/office-product/reports/signals-pilot/p2/report.md)
