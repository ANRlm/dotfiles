package main

import (
	"time"
)

// DemoTopology provides a rich mock fleet topology for standalone visual/interaction testing.
func DemoTopology() *FleetTopology {
	now := time.Now()
	w1 := &TopoNode{
		Key: "worker:lighthouser-erp:lig-2062", ID: "lig-2062", Role: RoleWorker, Owner: "lighthouser-erp", ParentKey: "sm:lighthouser-erp",
		Title: "TEST 环境路由与健康检查诊断", Summary: "Deploy Test 成功，正在核对 invokeId 访问链路", FullDetail: "发布流水线日志确认 Deploy Test 成功且 /health.commit=025bbe49；正在验证只读诊断入口。",
		Badge: "进行中", Status: StatusActive, Harness: "codex", Model: "gpt-5.4", Kind: "ship", Repo: "lighthouser",
		LastActivityAt: now.Add(-2 * time.Minute),
		Timeline: []StatusEvent{
			{Verb: "working", At: now.Add(-2 * time.Minute), Body: "Deploy Test 成功，核对 invokeId 访问结果"},
			{Verb: "working", At: now.Add(-15 * time.Minute), Body: "触发测试环境镜像构建与健康校验"},
		},
	}
	w2 := &TopoNode{
		Key: "worker:lighthouser-erp:lig-2184", ID: "lig-2184", Role: RoleWorker, Owner: "lighthouser-erp", ParentKey: "sm:lighthouser-erp",
		Title: "ERP 外部库存字段不兼容回退方案", Summary: "需确认是否在 ERP HTTP 400 时静默降级创建人字段", FullDetail: "测试 ERP 查询有匹配行时返回 HTTP 400，待拍板：降级忽略可选字段或阻断写入。",
		Badge: "待拍板", Status: StatusAlert, Harness: "agy", Model: "gemini-3.1", Kind: "ship", Repo: "lighthouser", PRNum: "#2971", PRURL: "https://github.com/lighthouser-agent/lighthouser/pull/2971",
		Actionable: true, LastActivityAt: now.Add(-5 * time.Minute),
		Timeline: []StatusEvent{
			{Verb: "needs-decision", At: now.Add(-5 * time.Minute), Body: "ERP 返回 400，确认可选字段回退策略"},
		},
	}
	w3 := &TopoNode{
		Key: "worker:lighthouser-erp:lig-2248", ID: "lig-2248", Role: RoleWorker, Owner: "lighthouser-erp", ParentKey: "sm:lighthouser-erp",
		Title: "NapCat 插件发送回执丢失修复", Summary: "已复现缺失 retcode 问题，长时间未上报新进展", FullDetail: "main 复现缺失 rejection retcode 并合并发送/上报失败路径，已超过 38 分钟无新事件，建议核查。",
		Badge: "修复中", Status: StatusActive, Harness: "codex", Kind: "ship", Repo: "napcat-plugin",
		LastActivityAt: now.Add(-38 * time.Minute),
	}
	w4 := &TopoNode{
		Key: "worker:lighthouser-erp:audit-wxid", ID: "audit-wxid", Role: RoleWorker, Owner: "lighthouser-erp", ParentKey: "sm:lighthouser-erp",
		Title: "核对微信号提示与精确匹配", Summary: "CI 全部通过，等待合入 develop", FullDetail: "PR #2952 已通过复评，所有必需检查通过。",
		Badge: "待合并", Status: StatusDone, Harness: "codex", Kind: "ship", Repo: "lighthouser", PRNum: "#2952", PRURL: "https://github.com/lighthouser-agent/lighthouser/pull/2952",
		LastActivityAt: now.Add(-9 * time.Minute),
	}

	w5 := &TopoNode{
		Key: "worker:kb:kb-3-impl", ID: "kb-3-impl", Role: RoleWorker, Owner: "kb", ParentKey: "sm:kb",
		Title: "LIG-1544 三件套单一源公开版显式可见", Summary: "重构公开包编译清单，避免空权限泄露", FullDetail: "实现显式 public 过滤与 enriched manifest 同步。",
		Badge: "进行中", Status: StatusActive, Harness: "agy", Kind: "ship", Repo: "knowledge-base",
		LastActivityAt: now.Add(-1 * time.Minute),
	}
	w6 := &TopoNode{
		Key: "worker:kb:kb-5-docs", ID: "kb-5-docs", Role: RoleWorker, Owner: "kb", ParentKey: "sm:kb",
		Title: "按最终状态重写知识库文档", Summary: "等待 kb-3-impl 与 audit-wxid 合入后启动", FullDetail: "待上游结构收敛后统一更新文档。",
		Badge: "等依赖", Status: StatusWait, Kind: "ship", Repo: "knowledge-base", BlockedBy: []string{"kb-3-impl", "audit-wxid"},
		LastActivityAt: now.Add(-14 * time.Minute),
	}
	q1 := &TopoNode{
		Key: "worker:kb:kb-6-clean", ID: "kb-6-clean", Role: RoleWorker, Owner: "kb", ParentKey: "sm:kb",
		Title: "旧版编译器目录清理", Summary: "等待 kb-5-docs 完成后排期", FullDetail: "确认无旧链路引用后再删除历史目录。",
		Badge: "待排期", Status: StatusWait, Kind: "ship", Repo: "knowledge-base", BlockedBy: []string{"kb-5-docs"}, IsQueued: true,
	}

	sm1 := &TopoNode{
		Key: "sm:lighthouser-erp", ID: "lighthouser-erp", Role: RoleSecondMate, Owner: "lighthouser-erp", ParentKey: "firstmate",
		Title: "lighthouser-erp", Summary: "4 个 Worker 运行，PR #2971 待拍板", FullDetail: "负责 Lighthouser 主线、评测与 ERP 跨仓任务协调。",
		Scope: "Lighthouser 主线与 ERP、评测平台与飞书机器人跨仓改动", Projects: []string{"lighthouser", "lighthouser-eval", "erp-admin", "erp-web"},
		Badge: "1 待拍板", Status: StatusAlert, Harness: "pi", Model: "gpt-6.2-astra", Effort: "high", AgentAlive: "alive", EndpointExists: true,
		LastActivityAt: now.Add(-1 * time.Minute),
		Stats:          NodeStats{NeedYou: 1, Working: 2, Done: 1, TotalWorkers: 4},
	}
	sm2 := &TopoNode{
		Key: "sm:kb", ID: "kb", Role: RoleSecondMate, Owner: "kb", ParentKey: "firstmate",
		Title: "kb", Summary: "推进 kb-3-impl，kb-5 等待前置合入", FullDetail: "知识库编译、夜间流程与公开版发布链路。",
		Scope: "knowledge-base 仓库编译、夜间流程及消费端", Projects: []string{"knowledge-base", "lighthouser"},
		Badge: "1 运行中", Status: StatusActive, Harness: "pi", Model: "gpt-6.2-astra", Effort: "high", AgentAlive: "alive", EndpointExists: true,
		LastActivityAt: now.Add(-3 * time.Minute),
		Stats:          NodeStats{Working: 1, Waiting: 1, Queued: 1, TotalWorkers: 2},
	}
	sm3 := &TopoNode{
		Key: "sm:icsuper", ID: "icsuper", Role: RoleSecondMate, Owner: "icsuper", ParentKey: "firstmate",
		Title: "icsuper", Summary: "小程序只读复核完成，当前空闲待命", FullDetail: "已完成 LIG-1544 小程序侧兼容性复核，详见 data/kb-lig1544-xcx-review.md。",
		Scope: "小程序本体、前后端及小程序 AI 知识库", Projects: []string{"icsuper-xcx", "icsuper-admin", "icsuper-web"},
		Badge: "空闲", Status: StatusIdle, Harness: "pi", Model: "gpt-6.2-astra", Effort: "high", AgentAlive: "alive", EndpointExists: true,
		LastActivityAt: now.Add(-12 * time.Minute),
		Stats:          NodeStats{},
	}
	landed1 := &TopoNode{
		Key: "landed:lighthouser-erp:pr-2962", ID: "lig-2253", Role: RoleWorker, Owner: "lighthouser-erp", ParentKey: "sm:lighthouser-erp",
		Title: "公司名片核身匹配归一化", Badge: "已完成", Status: StatusDone, Date: "2026-12-03", PRNum: "#2962",
		PRURL: "https://github.com/lighthouser-agent/lighthouser/pull/2962", Repo: "lighthouser", Kind: "ship", IsLanded: true,
	}

	stats := NodeStats{NeedYou: 1, Working: 3, Waiting: 1, Done: 1, Queued: 1, TotalWorkers: 6, OnlineMates: 3, TotalMates: 3}
	fm := &TopoNode{
		Key: "firstmate", ID: "firstmate", Role: RoleFirstMate, Owner: "main", ParentKey: "captain",
		Title: "First Mate", Summary: "3/3 二副在线 · 心跳 8s前", FullDetail: "正在协调 3 个 Second Mate 与 6 个活跃 Worker，上报 1 项需拍板事项。",
		Badge: "1 待上报", Status: StatusAlert, PID: 74027, BeatSource: "watcher", AgentAlive: "alive", LastActivityAt: now.Add(-8 * time.Second), Stats: stats,
	}
	capNode := &TopoNode{
		Key: "captain", ID: "captain", Role: RoleCaptain, Owner: "captain",
		Title: "Captain", Summary: "待拍板：lighthouser-erp/lig-2184 #2971", FullDetail: "• [lighthouser-erp · 待拍板] ERP 外部库存字段不兼容回退方案 — 确认 HTTP 400 降级策略",
		Badge: "1 待拍板", Status: StatusAlert, AlertLabel: "待拍板", EdgeLabel: "待拍板", LastActivityAt: now, Stats: stats,
	}

	return &FleetTopology{
		Captain:      capNode,
		FirstMate:    fm,
		SecondMates:  []*SecondMateGroup{{Mate: sm1, Workers: []*TopoNode{w2, w1, w3, w4}, Landed: []*TopoNode{landed1}}, {Mate: sm2, Workers: []*TopoNode{w5, w6}, Queued: []*TopoNode{q1}}, {Mate: sm3}},
		NeedYouItems: []*TopoNode{w2},
		Owners:       []string{"main", "lighthouser-erp", "kb", "icsuper"},
		UpdatedAt:    now,
	}
}
