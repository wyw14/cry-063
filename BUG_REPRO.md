# 审计 token 泄露

审计投影在脱敏后又加入 token 预览字段，导致敏感 token 出现在返回 JSON 中。

触发：读取审计列表并检查 metadata。错误表现是 token 字段不是 *** 掩码。
