# ai-toolkit

[![Go Reference](https://pkg.go.dev/badge/github.com/jjmrocha/ai-toolkit.svg)](https://pkg.go.dev/github.com/jjmrocha/ai-toolkit)
![Go](https://img.shields.io/badge/go-1.27.5%2B-00ADD8?logo=go)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

Go packages for LLM applications: a chat client for OpenRouter, Ollama, Anthropic
and llama.cpp, typed tools, MCP servers, skills, and an agent loop that uses them
all.

I built this toolkit for my own projects, and it follows my own preferences.
More mature libraries exist, but if this one fits your needs, use it. It is
still at v0, so a new release can change the API.

```bash
go get github.com/jjmrocha/ai-toolkit
```

It needs Go 1.27.5 or newer, on Linux or macOS. On Windows, only `llm`,
`decision` and `tools` compile, because the other packages depend on Unix
process signals.

## Quick start

This program gives an agent the current date and asks it a question that needs
it. The model runs on a local Ollama server, so pull it first with
`ollama pull qwen3:8b`.

```go
package main

import (
	"context"
	"fmt"
	"log"

	"github.com/jjmrocha/ai-toolkit/agent"
	"github.com/jjmrocha/ai-toolkit/llm"
	"github.com/jjmrocha/ai-toolkit/packs"
	"github.com/jjmrocha/ai-toolkit/tools"
)

func main() {
	if err := run(context.Background()); err != nil {
		log.Fatal(err)
	}
}

func run(ctx context.Context) error {
	model, err := llm.New(llm.Config{Provider: llm.ProviderOllama})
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
| [`llm`](#llm) | One chat API for OpenRouter, Ollama, Anthropic and llama.cpp |
| [`decision`](#decision) | Yes/no, choice and score questions, answered with probabilities |
| [`tools`](#tools) | A schema builder, typed argument access, and one place to approve every tool call |
| [`mcp`](#mcp) | Starts a stdio MCP server and adds its tools to your own |
| [`skills`](#skills) | Instructions the model loads only when it needs them |
| [`packs`](#packs) | Ready-made tools for the web, code, shell, files, dates and more |
| [`agent`](#agent) | Runs tool calls, compacts the context and resumes saved sessions |
| [`subagent`](#subagent) | Hands a task to a second agent and returns only its answer |

The sections below show the main use of each package. The full API is on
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

Each request names its own model and effort, so one client serves every model of
a provider. To use a different provider, change `Provider` in the config and
`Model` in the request. Ollama needs no API key, and llama.cpp needs one only if
you started the server with one.

`Effort` sets how much the model reasons, from `EffortOff` to `EffortMax`, and
each provider gets its equivalent setting. Some models reject some efforts. To
see which ones a model accepts, call `ModelInfo` and read `Capabilities.Efforts`.
`ModelInfo` also returns the context window, and tells whether the model supports
tool calls and images. The client keeps these details after the first lookup.

`Chat` returns the reply when it is complete, so you cannot show the text while
the model writes it. Messages contain only text, even for a model that accepts
images.

With Ollama, set `num_ctx` on the model. Without it, the server may use a smaller
context window than the one `ModelInfo` reports.

With llama.cpp, start the server yourself. The client looks for it at
`http://localhost:9931`, unless you set `BaseURL`. `ModelInfo` makes the server
load the model, so the first call can take a while.

### `decision`

A decision model answers typed questions about a text, and gives a probability
for each possible answer.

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

The question types are `YesNo`, `Choice` and `Score`, and each has its own answer
type. The package applies no threshold: you decide how sure the model must be.
One request can ask several questions about the same state, and the model answers
them in parallel.

On OpenRouter, the default model list leaves decision models out. To find them,
send `GET https://openrouter.ai/api/v1/models?output_modalities=decisions`. For a
local model, set `Provider` to `decision.ProviderOllama` and use a model such as
`nimble`. This needs Ollama 0.35 or later. On a llama.cpp server, set `Provider`
to `decision.ProviderLlamaCpp` and use a decision model such as
`ggml-org/Kev-4B-GGUF:Q4_K_M`.

### `tools`

A tool is a definition that the model sees and a Go function that runs the call:

```go
func weather(ctx context.Context, args map[string]any) (string, error) {
	city, err := tools.NewArguments(args).GetString("city")
	if err != nil {
		return "", err
	}

	return weatherFor(ctx, city)
}
```

Register it in a `ToolBox`, offer the box's tools to the model, and run the calls
that come back:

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

The agent does this loop for you, so you need it only when you use `llm` without
`agent`.

- `ObjectBuilder` builds the JSON Schema, with nested objects and arrays to any depth.
- `Arguments` returns an error when an argument is missing or has the wrong type. The agent sends that error to the model, which can then correct the call.
- `SetInterceptor` sets a function that runs before every tool call, including the calls to MCP and pack tools. It gets the tool's definition and the call. Use it to ask for approval or to keep an audit trail.

### `mcp`

```go
cfg := mcp.ClientConfig{
	Name:    "playwright",
	Command: "npx",
	Args:    []string{"-y", "@playwright/mcp@latest"},
}

client, err := mcp.NewClient(ctx, cfg, toolBox)
if err != nil {
	return err
}
defer client.Close()
```

The client starts the server and registers each of its tools as `<Name>__<tool>`,
here `playwright__<tool>`. When the server changes its tool list, the client
updates the `ToolBox`. `Close` stops the server and removes its tools.

- `NoToolPrefix` keeps the server's own tool names. `NewClient` then fails with `tools.ErrToolNameTaken` if one of them is already in the `ToolBox`.
- `IncludedTools` and `ExcludedTools` choose which tools to register.
- `InheritEnv` names the environment variables to pass to the server. By default it gets only basic ones, such as `PATH` and `HOME`, so your API keys stay out.
- `Manager` starts and stops several servers by name, with all their tools in one `ToolBox`.

### `skills`

A skill is a folder with a `SKILL.md` file:

```markdown
---
name: git-release
description: Draft release notes and propose a version bump
---

Read the merged PRs since the last tag, then ...
```

Add the folder to a collection, and give the collection to an agent session:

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

The system prompt gets only the name and description of each skill. The model
loads the instructions when a task matches, so a large collection uses few tokens
until then. A skill folder can also contain files for the model to read and
scripts for it to run.

`AddClaudeSkill` adds a skill by name from `~/.claude/skills`.

### `packs`

A pack registers a set of ready-made tools in one call:

```go
pack, err := packs.WebTools(ctx, toolBox, packs.WebConfig{})
if err != nil {
	return err
}
defer pack.Close()
```

| Pack | Gives the model | Needs |
| --- | --- | --- |
| `WebTools` | Web search, page fetching and crawling, via [DonSeTch](https://github.com/dondai44423/donsetch) | `npx` |
| `CodingTools` | Code navigation and editing by symbol in one project, via [Serena](https://github.com/oraios/serena), with a read-only mode | `uvx`; a project folder |
| `ThinkingTools` | Step-by-step reasoning it can revise and branch, via [sequential-thinking](https://github.com/modelcontextprotocol/servers/tree/main/src/sequentialthinking) | `npx`; Node.js 24 or newer |
| `LibraryTools` | Current documentation for libraries and frameworks, via [context7](https://github.com/upstash/context7) | `npx`; Node.js 20.18.1 or newer; `CONTEXT7_API_KEY` optional |
| `FinanceTools` | Quotes, price history, financial statements, news and other market data from Yahoo Finance, via [yfmcp](https://github.com/narumiruna/yfinance-mcp) | `uvx` |
| `ShellTools` | A `/bin/sh` command runner | Nothing |
| `FileTools` | The files in one folder and nothing outside it, with a read-only mode | Nothing |
| `DateTools` | The date, time of day and time zone | Nothing |
| `DecisionTools` | Typed questions to a decision model | A `decision.Decision` |
| `SubAgentTools` | A `subagent` tool that hands a task to another agent | A `subagent.Manager` |

The first five packs start an MCP server. `npx` or `uvx` must be on your `PATH`,
and downloads a fixed version of the server on the first run. Always call `Close`
on these packs, because the server runs until you do or your program exits.

Their tools have the server's prefix, such as `donsetch__web_search`, unless you
set `NoToolPrefix` in the pack's config. Without a prefix, a pack fails with
`tools.ErrToolNameTaken` if one of its tool names is already in the `ToolBox`. The
other five packs always check for this.

Most packs also have usage instructions for the model. Read them with
`Instructions` and add them to your system prompt. The agent does not do this for
you.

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

`Process` calls the model, runs the tools it asks for, and repeats until the model
gives a final answer. If a tool fails, the model gets the error text and can try
something else. `MaxIterations` limits the number of model calls.

When the last reply used more than 85% of the model's context window, the next
`Process` call first replaces the older turns with a summary. The last turn keeps
its text and tool calls, but not the model's thinking. To use another percentage,
set `CompactionThresholdPercent`.

To save a session, store what `Messages` returns. To resume it, pass those
messages in `SessionConfig.Messages`.

- `ChangeModel` and `ChangeEffort` take effect from the next turn.
- When the model asks for several tools in one reply, the agent runs them at the same time and sends back the results in the order of the calls. Each tool must be safe for concurrent use.
- `Config.Interceptor` can change the text, the model or the effort of one user message. For example, it can send an easy question to a smaller model.
- `Feedback` reports tool calls, token usage, compaction and session events while the agent works. To print them, pass `NewStdoutFeedback` to `SetFeedback`.
- `Response.Metadata` contains the token usage of the final reply, its stop reason, and the time spent in the model and in tools.
- `agent.New` accepts any type that implements `agent.LLM`, so you can test an agent with a fake model.

### `subagent`

A sub-agent does a task in its own conversation, and the main agent gets only the
answer. Its context stays small, even when the task reads many files.

```go
manager := subagent.NewManager()

explorer := subagent.Config{
	Name:        "explore",
	Description: "Finds code and answers questions about the codebase",
	Prompt:      "You explore a codebase and report what you find.",
	LLM:         model,
	Agent:       agent.Config{Model: "openai/gpt-4o", MaxIterations: 20},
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

The main agent now has a `subagent` tool. Its description lists the registered
sub-agents, so register all of them before you call `SubAgentTools`. From your own
code, start one with `manager.Run`.

Each sub-agent has its own prompt, tools and skills, and inherits nothing from the
agent that calls it. Do not give it the `ToolBox` that holds the `subagent` tool,
because it could then start more sub-agents with no limit.

Runs can happen at the same time, also of the same sub-agent. Each run gets its
own agent and its own copy of the `ToolBox`. The tools themselves are shared, so
they must be safe for concurrent use.

`SetFeedback` reports the progress of each run, with its session ID in every
event. `RunningCount` tells how many runs are in progress. `SetDebugger` gives you
the whole conversation when a run ends, so you can see how the sub-agent followed
its instructions.

## Security

`ShellTools`, `CodingTools`, skill scripts and MCP servers run with the authority
of your program over the whole filesystem. `ShellTools` also gets your full
environment, with any credentials in it. MCP servers and skill scripts get a
filtered environment, but they can still read credential files on disk.

Register these tools only for a model and a conversation that you trust with this
access. Take MCP commands and skill folders only from your own configuration.

`WebTools`, `LibraryTools` and `FinanceTools` send the model's queries to outside
services. `DecisionTools` sends its input to the decision provider.

An interceptor covers only the `ToolBox` you set it on. If a sub-agent needs a
policy, set an interceptor on its own `ToolBox`. Use that interceptor for auditing
too, because the sub-agent `Feedback` does not report tool arguments.

## License

MIT, see [LICENSE](LICENSE).
