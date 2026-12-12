# ai-toolkit

[![Go Reference](https://pkg.go.dev/badge/github.com/jjmrocha/ai-toolkit.svg)](https://pkg.go.dev/github.com/jjmrocha/ai-toolkit)
![Go](https://img.shields.io/badge/go-1.27.1%2B-00ADD8?logo=go)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

Go packages for LLM applications: one chat API, tools, MCP, skills, and an
agent loop that uses them.

I built this toolkit for my own projects, and it follows my own preferences.
More mature libraries exist. If this one fits your needs, use it.

```bash
go get github.com/jjmrocha/ai-toolkit
```

## Quick start

An agent that knows today's date, running on a local Ollama model:

```go
func run(ctx context.Context) error {
	modelCfg := llm.Config{
		Provider: llm.ProviderOllama,
	}

	model, err := llm.New(modelCfg)
	if err != nil {
		return err
	}

	toolBox := tools.NewToolBox()

	datePack, err := packs.DateTools(toolBox)
	if err != nil {
		return err
	}
	defer datePack.Close()

	agentCfg := agent.Config{
		Model:         "qwen3:8b",
		MaxIterations: 10,
	}

	agt, err := agent.New(ctx, agentCfg, model)
	if err != nil {
		return err
	}
	defer agt.Close()

	session := agent.SessionConfig{
		Prompt:  "You are a helpful assistant.",
		ToolBox: toolBox,
	}
	agt.StartSession(session)

	resp, err := agt.Process(ctx, "How many days until Christmas?")
	if err != nil {
		return err
	}

	fmt.Println(resp.Content)

	return nil
}
```

## Packages

| Package | What it does |
| --- | --- |
| [`llm`](#llm) | One chat API for OpenRouter, Ollama and Anthropic |
| [`decision`](#decision) | Yes/no, choice and score questions, answered with probabilities instead of text |
| [`tools`](#tools) | A schema builder, typed argument access, and one place to approve every tool call |
| [`mcp`](#mcp) | Starts a stdio MCP server and adds its tools to your other tools |
| [`skills`](#skills) | Instructions the model loads only when it needs them |
| [`packs`](#packs) | Ready-made tools for the web, code, shell, files, dates and more, in one call each |
| [`agent`](#agent) | Runs tool calls, compacts the context and resumes saved sessions |
| [`subagent`](#subagent) | Hands a task to a second agent and returns only its answer |

The full API reference is on
[pkg.go.dev](https://pkg.go.dev/github.com/jjmrocha/ai-toolkit).

### `llm`

```go
cfg := llm.Config{
	Provider: llm.ProviderOpenRouter,
	APIKey:   os.Getenv("OPENROUTER_API_KEY"),
}

model, err := llm.New(cfg)
if err != nil {
	return err
}

messages := []llm.Message{
	llm.SystemMessage{Content: "You are concise."},
	llm.UserMessage{Content: "What is the capital of Portugal?"},
}

request := llm.ChatRequest{
	Model:    "openai/gpt-4o",
	Effort:   llm.EffortLow,
	Messages: messages,
}

reply, err := model.Chat(ctx, request)
if err != nil {
	return err
}

fmt.Println(reply.Content)
```

- The client holds no model. Each `ChatRequest` names the model and the effort, so one client serves every model of a provider.
- To use a different provider, change `Provider` in the config and `Model` in the request. Ollama needs no API key.
- `Effort` sets how much the model reasons, from `EffortOff` to `EffortMax`. Each provider gets its equivalent setting. Not every model accepts every effort; `ModelInfo.Capabilities.Efforts` lists the ones it does.
- `New` sends no request. `ModelInfo` asks the provider for the context window and capabilities of the models you name. The capabilities tell whether a model supports tool calling, reasoning and image input. For an Ollama model, set `num_ctx` on the model. Without it, Ollama may use a smaller window than the one `ModelInfo` reports.
- The client keeps each model's details after the first lookup, so later lookups of that model send no request. Concurrent lookups of one model share a request. A failed lookup is not kept.
- Each reply contains the model and effort of its request, the token usage, the prompt-cache reads and writes, and the provider's stop reason.

### `decision`

```go
cfg := decision.Config{
	Provider: decision.ProviderOpenRouter,
	APIKey:   os.Getenv("OPENROUTER_API_KEY"),
	Model:    "typesafe/jev-1.13",
}

model, err := decision.New(cfg)
if err != nil {
	return err
}

team := decision.Choice{
	Instructions: "Which team should own this ticket?",
	Options: map[string]string{
		"payments": "Checkout, billing, or payment processing",
		"frontend": "Rendering, layout, or browser compatibility",
	},
}

req := decision.Request{
	State:     "My checkout page shows a blank screen after I click Pay.",
	Questions: map[string]decision.Question{"team": team},
}

resp, err := model.Ask(ctx, req)
if err != nil {
	return err
}

answer := resp.Answers["team"].(decision.ChoiceAnswer)
fmt.Println(answer.Selected, answer.Confidence)
```

- There are three question types: `YesNo`, `Choice` and `Score`. Each one has its own answer type.
- Each answer contains probabilities. You decide which threshold to apply.
- One request can ask several questions about the same state. The model answers them in parallel.
- You can use any OpenRouter decision model as `Model`. To list these models, send `GET https://openrouter.ai/api/v1/models?output_modalities=decisions`. The default model list does not include them.
- To use a local Ollama server, set `Provider` to `decision.ProviderOllama` and `Model` to an Ollama decision model, such as `nimble`. Ollama needs no API key and must be version 0.35 or later.

### `tools`

```go
func weather(ctx context.Context, args map[string]any) (string, error) {
	city, err := tools.NewArguments(args).GetString("city")
	if err != nil {
		return "", err
	}

	return weatherFor(ctx, city)
}
```

```go
weatherTool := llm.Tool{
	Name:        "get_weather",
	Description: "Get the current weather for a city",
	Schema: tools.NewObjectBuilder().
		String("city", "The city to look up", true).
		Build(),
}

toolBox := tools.NewToolBox()
if err := toolBox.Add(weatherTool, weather); err != nil {
	return err
}

reply, err := model.Chat(ctx, llm.ChatRequest{
	Model:    "openai/gpt-4o",
	Messages: messages,
	Tools:    toolBox.Tools(),
})
if err != nil {
	return err
}

messages = append(messages, *reply)

for _, call := range reply.ToolCalls {
	result, err := toolBox.Execute(ctx, call)
	if err != nil {
		return err
	}

	messages = append(messages, *result)
}
```

- `ObjectBuilder` builds JSON Schemas of any depth.
- `Arguments` reads a call's arguments with typed accessors. The accessors return errors and never panic.
- `SetInterceptor` sets a function that runs before every tool call, MCP and pack tools included. Use it to ask for approval or to keep an audit trail.
- `Tools` returns the tools sorted by name. The tool list is then the same on each request, so the provider can cache the prompt.

### `mcp`

```go
cfg := mcp.ClientConfig{
	Name:    "playwright",
	Command: "npx",
	Args:    []string{"@playwright/mcp@latest"},
}

client, err := mcp.NewClient(ctx, cfg, toolBox)
if err != nil {
	return err
}
defer client.Close()
```

- The client registers each server tool as `<Name>__<tool>`. Set `NoToolPrefix` to keep the server's own tool names. Then `NewClient` fails with `ErrToolNameTaken` if a name is already in the `ToolBox`. When the server's tool list changes, the client updates the registered tools.
- `Close` stops the server process and removes its tools. If the server disconnects, the client also removes its tools.
- The server gets a filtered set of environment variables. To give it other variables, name them in `InheritEnv`.
- `IncludedTools` and `ExcludedTools` choose which of the server's tools to register.
- `Manager` starts and stops several servers by name. All their tools go into one `ToolBox`.

### `skills`

A skill is a folder that contains a `SKILL.md` file:

```markdown
---
name: git-release
description: Draft release notes and propose a version bump
---

Read the merged PRs since the last tag, then ...
```

```go
collection := skills.NewCollection()

if err := collection.Add("./skills/git-release"); err != nil {
	return err
}

session := agent.SessionConfig{
	Prompt:  "You are a release assistant.",
	ToolBox: toolBox,
	Skills:  collection,
}
agt.StartSession(session)
```

- At the start, the model gets only the name and description of each skill. A skill's body adds no tokens until the model loads it.
- A skill can include files and scripts. The model can read the files and run the scripts.
- `AddClaudeSkill` adds a skill by name from `~/.claude/skills`.

### `packs`

```go
pack, err := packs.WebTools(ctx, toolBox, packs.WebConfig{})
if err != nil {
	return err
}
defer pack.Close()
```

| Pack | Gives the model | Needs |
| --- | --- | --- |
| `WebTools` | Web search, page fetching and crawling, via [DonSeTch](https://github.com/dondai44423/donsetch) | `npx` on `PATH` |
| `CodingTools` | Symbol-aware code navigation and editing in one project, via [Serena](https://github.com/oraios/serena). The model cannot switch to another project. Read-only mode registers only the reading and navigation tools | `uvx` on `PATH`; a project folder |
| `ThinkingTools` | Step-by-step reasoning it can revise and branch, via [sequential-thinking](https://github.com/modelcontextprotocol/servers/tree/main/src/sequentialthinking) | `npx` on `PATH`; Node.js 24 or newer |
| `LibraryTools` | Current documentation for libraries and frameworks, via [context7](https://github.com/upstash/context7) | `npx` on `PATH`; Node.js 20.18.1 or newer; `CONTEXT7_API_KEY` optional |
| `FinanceTools` | Market data from Yahoo Finance: quotes, price history, financial statements, analyst estimates, news, holders, funds, options and screeners, via [yfmcp](https://github.com/narumiruna/yfinance-mcp) | `uvx` on `PATH` |
| `ShellTools` | A `/bin/sh` command runner | Nothing |
| `FileTools` | The files in one folder, and no files outside it. Read-only mode registers only reading, listing and searching. The host can choose the prefix of the tool names | Nothing |
| `DateTools` | The date, time of day and time zone | Nothing |
| `DecisionTools` | Typed questions to a decision model | A `decision.Decision` |
| `SubAgentTools` | A `subagent` tool that hands a task to another agent | A `subagent.Manager` |

- The five MCP packs register their tools with the server's prefix, such as `donsetch__web_search`. To keep the server's own names, set `NoToolPrefix` in the pack's config, such as `WebConfig.NoToolPrefix`.
- The other packs fail with `mcp.ErrToolNameTaken` when one of their tool names is already in the `ToolBox`. An MCP pack fails the same way only when `NoToolPrefix` is set.
- Always call `Close` when you no longer need a pack. It removes the pack's tools and stops the server the pack started, if any.
- `Instructions` returns the pack's usage instructions for the system prompt. It returns nil when the pack has none.

### `agent`

```go
agentCfg := agent.Config{
	Model:         "openai/gpt-4o",
	Effort:        llm.EffortMedium,
	MaxIterations: 10,
}

agt, err := agent.New(ctx, agentCfg, model)
if err != nil {
	return err
}
defer agt.Close()

session := agent.SessionConfig{
	Prompt:  "You are a helpful weather assistant.",
	ToolBox: toolBox,
}
agt.StartSession(session)

resp, err := agt.Process(ctx, "What should I wear in Lisbon today?")
if err != nil {
	return err
}

fmt.Println(resp.Content)
```

- The agent runs the model's tool calls and sends the results back to the model. It continues until the model gives a final answer.
- When a tool fails, the agent sends the error text to the model, so the model can recover.
- Before the context window is full, the agent summarizes the older turns.
- To save a session, call `Messages`. To resume it, pass those messages in `SessionConfig.Messages`.
- The agent holds the model and the effort. `agent.New` looks up the model's context window, so it fails when the provider does not offer the model.
- To change them between turns, call `ChangeModel` or `ChangeEffort`. The agent uses the new values from the next turn, and `ChangeModel` keeps the current model when the lookup fails. `ModelInfo` and `Effort` return the current values.
- To change the text, the model or the effort for each user message, set `Config.Interceptor`. It gets a copy of the conversation so far and the user's text, and returns an `Interception`. For example, it can add the skill to load, or pick a smaller model for an easy message. The model and the effort apply only to that message. An empty field means the user's text, the agent's model or the agent's effort.
- `agent.New` takes any `agent.Model`. An `llm.LLM` is one; a fake model lets you test an agent without a provider.
- `Response.Metadata` holds the final reply's token usage, stop reason, model and effort, and the round's tool calls and durations.
- `Feedback` reports tool calls, token usage, context compaction and session events. To handle only some events, embed `NopFeedback` in your type. `NewStdoutFeedback` prints every event.

### `subagent`

```go
explorerAgent, err := agent.New(ctx, agent.Config{Model: "openai/gpt-4o", MaxIterations: 20}, model)
if err != nil {
	return err
}

manager := subagent.NewManager()

explorer := subagent.Config{
	Name:        "explore",
	Description: "Finds code and answers questions about the codebase",
	Prompt:      "You explore a codebase and report what you find.",
	Agent:       explorerAgent,
	ToolBox:     readOnlyTools,
}

if err := manager.Register(explorer); err != nil {
	return err
}

pack, err := packs.SubAgentTools(toolBox, manager)
if err != nil {
	return err
}
defer pack.Close()
```

- Each sub-agent has its own prompt, tools and skills, and runs on the `agent.Agent` you give it. It inherits nothing from the agent that calls it.
- Each run starts a new conversation and closes it after the final answer. The calling agent gets only the answer, so its context stays small.
- The `subagent` tool's description lists the sub-agents, and the model picks one by name. Register every sub-agent before you call `SubAgentTools`.
- Do not give a sub-agent the `ToolBox` that holds the `subagent` tool. Its runs could then start sub-agents with no limit.
- To start a sub-agent from your own code, call `Run`.
- Only one run of an `agent.Agent` can be in progress at a time. While it runs, `Run` returns `ErrAgentBusy` for every name registered with that agent.
- `SetFeedback` installs a `Feedback` that reports the start, end, tool calls and token usage of each run. Each event includes the sub-agent's name.
- `Run` replaces the `agent.Feedback` of the sub-agent's agent.
- `SetDebugger` installs a `Debugger` that receives the full conversation and the error of each run, so you can save it and review how the sub-agent followed its instructions. A failed run gives the conversation up to where the child stopped.

## Security

`ShellTools`, `CodingTools`, skill scripts and MCP server commands run with
your program's authority over the whole filesystem. `ShellTools` also inherits
your environment and any credentials in it. MCP servers and skill scripts get a
filtered environment, but they can still read credential files on disk.

Register these tools only for a model and a conversation that you trust with
this access. Take MCP commands and skill folders only from your own
configuration.

Each sub-agent uses its own `ToolBox`. An interceptor on the main `ToolBox`
does not see the sub-agent's tool calls. If a sub-agent needs a policy, set an
interceptor on that sub-agent's `ToolBox`. The sub-agent `Feedback` does not
report tool arguments, so use that interceptor to audit them.

## License

MIT, see [LICENSE](LICENSE).
