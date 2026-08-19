# 取消下载未生效

请求 context 已取消时，下载 worker 脱离原 context 继续执行并提交 verified，导致取消后的缓存和配额副作用仍然存在。

触发：创建领取任务后立即取消 context，再运行下载 worker。错误表现是调用返回成功或领取状态被标成 verified。
