# AIPRO 工作流编排设计

## 背景

AIPRO 已有完整的 issue、父子 issue、智能体与小队指派、运行时领任务、
task 进度回传、自动重试、自动化触发和执行日志能力。当前缺口不是任务执行器，
而是位于这些能力之上的确定性编排层：把一个主 issue 拆成可复用的节点，
按依赖顺序启动子 issue，并在失败、重试、暂停和服务重启后保持一致状态。

本设计采用用户确认的产品模型：

- 一个主 issue 表示整个目标和最终交付；
- 每个工作流节点创建一个真实子 issue；
- 子 issue 继续使用现有负责人、评论、状态、附件、task 和运行时能力；
- 工作流只负责定义依赖、启动节点、汇合结果和维护运行状态。

## 目标

1. 在左侧导航增加"工作流"，提供工作流列表、编辑、发布和运行记录。
2. 支持用 YAML 定义工作流，并把定义渲染成从左到右的节点图。
3. 支持自然语言生成 YAML 草稿，生成结果必须校验和确认后才能发布。
4. 先交付串行执行，再启用并行分支与多依赖汇合。
5. issue 可以选择普通执行或工作流执行。
6. 工作流失败后可观察、可重试、可重新指派，并能在服务重启后自动恢复。

## 非目标

第一阶段不实现：

- 任意 shell、容器或 Kubernetes 作业编排；
- 完整兼容 Open Workflow Specification；
- 条件表达式、无限循环、动态代码执行；
- 跨工作区工作流；
- 用工作流替换现有自动化触发器；
- 自动把主 issue 标记为 `done`；
- 嵌入 Dagu、Kestra、Argo 或 Temporal 服务。

## 开源技术选择

YAML 语义参考 Apache-2.0 的
[Open Workflow Specification](https://github.com/open-workflow-specification/specification)，
但只实现 AIPRO 需要的最小子集。图形编辑器使用 MIT 协议的
[React Flow](https://github.com/xyflow/xyflow)，从左到右布局使用
`@dagrejs/dagre`。

Dagu 的本地优先、YAML 和 AI 工作流理念值得借鉴，但当前仓库使用 GPLv3，
且其官方文档要求嵌入 Go API 的产品评估 GPL 或商业许可。因此 AIPRO 不复制、
链接或嵌入 Dagu 代码，只借鉴公开的产品概念。

## 产品模型

### 工作流模板

工作流是工作区级可复用模板。模板可以有多个版本：

- `draft` 版本可以编辑；
- `published` 版本不可修改；
- 修改已发布工作流时创建新草稿版本；
- 启动运行时复制已发布版本的编译结果作为快照；
- 模板后续修改不影响正在运行或已经结束的流程。

### Issue 执行方式

主 issue 有两种派生执行方式：

- `manual`：没有活动工作流运行，保持现有指派执行逻辑；
- `workflow`：存在活动 `workflow_run`，状态由编排器维护。

不在 issue 表保存冗余的 `execution_mode`。API 根据活动运行派生该字段，避免
issue 状态与工作流状态出现双重真相。

工作流运行期间：

- 主 issue 自动进入 `in_progress`；
- 未满足依赖的子 issue 保持 `backlog`；
- 已就绪节点进入 `todo`，现有指派逻辑负责触发智能体或小队；
- 人类负责的节点等待成员手动完成；
- 所有节点成功后，主 issue 自动进入 `in_review`，保留最终人工确认；
- 节点最终失败时，子 issue 和主 issue 进入 `blocked`，运行进入 `paused`；
- 用户可以修正描述、修改负责人并重试该节点；
- 取消整个运行时，未启动节点和主 issue 进入 `cancelled`。

活动运行存在时，服务端拒绝删除节点子 issue、手动启动尚未就绪节点，或者直接
把主 issue 改为 `done`。这些操作返回明确的 `409`，避免图形状态与 issue 状态
分叉。

## YAML 规范

第一版 DSL：

```yaml
apiVersion: aipro.ai/v1alpha1
kind: Workflow

metadata:
  name: 内容生产工作流
  description: 从需求分析到审稿

spec:
  defaults:
    failurePolicy: pause
    maxAttempts: 2

  nodes:
    clarify:
      type: issue
      title: 澄清需求
      assignee:
        type: agent
        ref: 需求分析智能体
      instruction: |
        分析主 issue，整理目标、范围和验收标准。

    research:
      type: issue
      title: 收集资料
      needs: [clarify]
      assignee:
        type: agent
        ref: 研究智能体

    draft:
      type: issue
      title: 撰写初稿
      needs: [research]
      assignee:
        type: agent
        ref: 内容智能体

    visual:
      type: issue
      title: 设计配图
      needs: [research]
      assignee:
        type: agent
        ref: 视觉智能体

    review:
      type: issue
      title: 综合审稿
      needs: [draft, visual]
      assignee:
        type: member
        ref: 詹老师
```

### 语义

- `nodes` 的 key 是发布版本内稳定的节点标识。
- 没有 `needs` 的节点是入口节点。
- 单个 `needs` 表示串行依赖。
- 多个节点依赖同一个前置节点时形成并行分支。
- 一个节点包含多个 `needs` 时形成汇合，全部前置成功后才可执行。
- `assignee.type` 第一版允许 `agent`、`squad` 和 `member`。
- `assignee.ref` 在草稿中使用名称；发布时解析并固化 UUID。
- `instruction` 写入节点子 issue 的描述，并附加主 issue 上下文。
- `failurePolicy` 第一版只允许 `pause`。
- `maxAttempts` 是节点级人工/业务重试上限；底层 task 的瞬时基础设施重试仍由
  现有 TaskService 负责，不重复计数。

### 编译和校验

后端 `WorkflowCompiler` 使用 `yaml.v3` 解析 YAML，输出规范化 JSON：

- 校验 API 版本、kind、必填字段和未知字段；
- 校验节点 key、标题、负责人类型和重试范围；
- 解析负责人名称并固化 UUID；
- 校验 `needs` 引用存在；
- 拒绝自依赖、环路、孤立错误引用和空工作流；
- 计算稳定拓扑顺序；
- 按最长依赖路径计算 `stage`；
- 保存节点和边的规范化快照；
- 返回带 YAML 行列位置的诊断信息。

第一里程碑的发布校验器限制为严格串行；第二里程碑解除限制，启用已经存在于
DSL 和编译结果中的并行与汇合语义，因此不需要迁移 YAML 格式。

## 自然语言生成

工作流编辑器顶部提供自然语言输入，例如：

> 先让研究智能体收集资料，再让内容智能体和视觉智能体并行工作，最后交给詹老师审稿。

用户选择一个可调用且运行时在线的智能体作为"生成智能体"。服务端复用现有
`agent_task_queue`，创建不绑定 issue 的 `workflow_authoring` task，并注入：

- AIPRO YAML schema；
- 当前工作区可用成员、智能体和小队目录；
- 用户自然语言；
- 只输出单个 YAML 文档的约束。

生成完成后，服务端提取 YAML 并调用同一个 `WorkflowCompiler`。前端只接收：

- YAML 草稿；
- 编译后的节点和边；
- 负责人解析结果；
- 校验诊断。

模型输出永远不能直接发布或执行。用户必须看到图形预览并点击"发布版本"。
没有在线运行时时仍可手动编辑 YAML。

## 执行架构

### 组件

1. `WorkflowCompiler`
   - 纯函数式解析、校验和编译；
   - 不写数据库；
   - 可被 API、自然语言生成和测试复用。

2. `WorkflowService`
   - 模板 CRUD、草稿保存、发布和版本查询；
   - 工作区权限检查；
   - 发布版本不可变。

3. `WorkflowOrchestrator`
   - 启动、暂停、恢复、取消和重试；
   - 创建主 issue 对应的节点子 issue；
   - 计算就绪节点并推进 issue；
   - 处理 issue 完成和 task 最终失败事件。

4. `WorkflowReconciler`
   - 周期扫描活动运行；
   - 恢复服务崩溃窗口中遗漏的推进事件；
   - 使用与实时事件相同的幂等编排函数。

5. 前端共享模块
   - `packages/core/workflows`：类型、schema、API、queries；
   - `packages/views/workflows`：列表、编辑器、运行图和 issue 集成；
   - Web 和桌面只负责路由接线。

### 启动数据流

1. 用户在主 issue 选择已发布工作流并点击"启动"。
2. 服务端锁定主 issue，确认不存在其他活动运行。
3. 在一个应用事务中创建 `workflow_run`、所有 `workflow_node_run` 和所有节点
   子 issue。
4. 子 issue 使用编译结果的 UUID 负责人、拓扑 `stage` 和 `backlog` 状态。
5. 事务提交后，编排器把入口节点推进到 `todo`。
6. 现有 issue 指派逻辑为智能体或小队排入 task；成员节点等待人工处理。

### 推进数据流

1. 子 issue 进入 `done`。
2. 编排器锁定所属 `workflow_run`。
3. 对应节点使用 compare-and-set 从 `running` 进入 `succeeded`。
4. 编排器计算全部依赖已成功的 `pending` 节点。
5. 就绪节点从 `backlog` 推进到 `todo`，触发现有执行链。
6. 如果全部节点成功，运行进入 `completed`，主 issue 进入 `in_review`。

并行节点使用同一次事务全部进入 `ready`，事务提交后分别触发 task。汇合节点仅在
所有 `needs` 节点为 `succeeded` 时启动。

## 数据模型

所有关系按仓库规范由应用层维护，不增加数据库外键或级联操作。索引使用独立的
`CREATE INDEX CONCURRENTLY` 迁移。

### `workflow`

- `id UUID`
- `workspace_id UUID`
- `title TEXT`
- `description TEXT`
- `created_by UUID`
- `archived_at TIMESTAMPTZ`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

### `workflow_version`

- `id UUID`
- `workspace_id UUID`
- `workflow_id UUID`
- `version INTEGER`
- `status TEXT`：`draft` / `published`
- `definition_yaml TEXT`
- `compiled_definition JSONB`
- `created_by UUID`
- `published_at TIMESTAMPTZ`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

发布后拒绝更新 `definition_yaml` 和 `compiled_definition`。

### `workflow_run`

- `id UUID`
- `workspace_id UUID`
- `workflow_id UUID`
- `workflow_version_id UUID`
- `root_issue_id UUID`
- `status TEXT`：`pending` / `running` / `paused` / `completed` / `cancelled`
- `definition_snapshot JSONB`
- `failure_reason TEXT`
- `created_by UUID`
- `started_at TIMESTAMPTZ`
- `completed_at TIMESTAMPTZ`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

活动状态的主 issue 只能有一个运行，由部分唯一索引保证。

### `workflow_node_run`

- `id UUID`
- `workspace_id UUID`
- `workflow_run_id UUID`
- `node_key TEXT`
- `issue_id UUID`
- `status TEXT`：
  `pending` / `ready` / `running` / `succeeded` / `blocked` / `cancelled`
- `stage INTEGER`
- `assignee_type TEXT`
- `assignee_id UUID`
- `attempt INTEGER`
- `last_error TEXT`
- `started_at TIMESTAMPTZ`
- `completed_at TIMESTAMPTZ`
- `created_at TIMESTAMPTZ`
- `updated_at TIMESTAMPTZ`

依赖关系保存在不可变的 `definition_snapshot` 中。第一版节点数量较小，编排器一次
加载运行节点状态并在 Go 中判断 readiness，避免增加依赖边表和复杂写放大。

### 清理

删除工作区、工作流或 issue 时，服务层在事务中显式清理关联行。活动运行中的
模板不可删除，只能归档；活动运行的主 issue 和节点 issue 不可删除。

## API

模板和版本：

- `GET /api/workflows`
- `POST /api/workflows`
- `GET /api/workflows/{workflowId}`
- `PATCH /api/workflows/{workflowId}`
- `POST /api/workflows/{workflowId}/versions`
- `POST /api/workflows/{workflowId}/publish`
- `POST /api/workflows/validate`
- `POST /api/workflows/generate`

运行：

- `POST /api/issues/{issueId}/workflow-runs`
- `GET /api/issues/{issueId}/workflow-run`
- `GET /api/workflow-runs/{runId}`
- `POST /api/workflow-runs/{runId}/pause`
- `POST /api/workflow-runs/{runId}/resume`
- `POST /api/workflow-runs/{runId}/cancel`
- `POST /api/workflow-node-runs/{nodeRunId}/retry`

所有响应通过 `packages/core/api/schemas.ts` 的 Zod schema 解析。工作区成员可以查看
和启动已发布工作流；`owner` / `admin` 可以发布、归档和管理模板。自然语言生成
只能调用当前用户有权调用的智能体。

## 界面

### 左侧导航

在"项目"之后、"自动化"之前增加"工作流"，路径为
`/{workspaceSlug}/workflows`。

### 工作流列表

展示：

- 名称和描述；
- 草稿/已发布版本；
- 节点数量；
- 最近运行状态；
- 编辑、复制、归档和新建入口。

### 工作流编辑器

采用四区结构：

1. 顶部自然语言输入和生成智能体选择；
2. 主区域 React Flow 横向节点图；
3. 右侧节点属性面板；
4. 可折叠 YAML 编辑器和校验诊断。

图与 YAML 使用编译结果同步，不做两套独立真相。拖拽连线、修改节点属性后重新生成
规范 YAML；直接编辑 YAML 后重新编译图。发布按钮仅在校验通过且负责人全部解析时
可用。

节点卡片显示：

- 标题和类型；
- 负责人头像；
- `stage`；
- 草稿校验状态，或运行时状态；
- 对应子 issue 链接。

### Issue 集成

主 issue 属性区增加"执行方式"：

- 普通执行；
- 使用工作流。

选择工作流时显示版本和节点预览。运行后，issue 正文上方显示只读横向运行图；
点击节点打开对应子 issue。暂停状态显示失败原因、"重试节点"、"修改负责人"和
"取消工作流"操作。

## 失败与恢复

### 节点失败

底层 task 的瞬时错误先走现有自动重试。仅当重试链耗尽时：

1. 节点进入 `blocked`；
2. 子 issue 进入 `blocked`；
3. 主 issue 进入 `blocked`；
4. 运行进入 `paused`；
5. 后续节点保持 `backlog`；
6. 用户修正后点击"重试节点"，attempt 增加并恢复运行。

第一版不自动跳过失败节点，避免下游在输入不完整时继续执行。

### 幂等与并发

- 编排操作先锁定 `workflow_run` 行；
- 节点状态使用 compare-and-set；
- `(workflow_run_id, node_key)` 唯一；
- 主 issue 的活动运行唯一；
- 重复 issue 完成、task 完成或 WebSocket 事件不会重复启动下游；
- 同一批并行节点在事务中统一变为 ready。

### 崩溃恢复

实时推进不是唯一保障。`WorkflowReconciler` 周期扫描 `running` 和 `paused`
运行，重新计算：

- 已完成但未同步的节点；
- 已满足依赖但仍为 pending 的节点；
- 所有节点已完成但运行未收口的情况；
- 最终失败但运行未暂停的情况。

因此服务器可在任意提交点重启，不需要人工修数据库。

## 测试

### 编译器

- 合法串行 YAML；
- 并行分支和汇合；
- 环路、自依赖和未知节点；
- 未知字段和错误类型；
- 负责人解析歧义和缺失；
- 拓扑顺序和 `stage` 稳定性；
- YAML 行列诊断。

### 后端

- 模板权限、版本不可变和工作区隔离；
- 创建主运行和全部子 issue 的原子性；
- 串行推进；
- 并行一次激活；
- 汇合等待全部依赖；
- task 自动重试期间不暂停；
- 最终失败后的阻塞、修改负责人和重试；
- 重复事件幂等；
- Reconciler 恢复遗漏事件；
- 取消与删除保护。

### 前端

- API schema 的畸形响应回退；
- YAML 与图同步；
- 校验错误定位；
- 发布权限；
- 主 issue 运行图；
- 暂停和重试操作；
- 中英文文案。

### 端到端

1. 创建串行工作流；
2. 发布并绑定主 issue；
3. 验证子 issue 自动创建和依次启动；
4. 模拟节点失败并重试；
5. 验证主 issue 最终进入 `in_review`；
6. 创建并行/汇合工作流，验证汇合节点只启动一次。

## 交付顺序

1. 数据表、sqlc 查询、纯编译器和 YAML 校验 API。
2. 模板 CRUD、草稿、发布版本和权限。
3. 串行编排器、子 issue 创建、失败暂停和 Reconciler。
4. 左侧导航、工作流列表、YAML 编辑器和主 issue 运行面板。
5. React Flow 横向编辑器与 YAML 双向同步。
6. 自然语言生成草稿。
7. 启用并行分支与汇合，完成压力和幂等测试。
8. 文档、Docker 重建、本地端到端验证和 GitHub 推送。

这个顺序先形成可运行的确定性闭环，再增加视觉编辑和 AI 生成。后续条件分支、
人工审批、子工作流和有界迭代建立在相同的版本、运行和节点状态模型上，不需要重写
第一版数据结构。
