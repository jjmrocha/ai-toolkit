# ai-toolkit

[![Go Reference](https://pkg.go.dev/badge/github.com/jjmrocha/ai-toolkit.svg)](https://pkg.go.dev/github.com/jjmrocha/ai-toolkit)
[![CI](https://github.com/jjmrocha/ai-toolkit/actions/workflows/ci.yml/badge.svg)](https://github.com/jjmrocha/ai-toolkit/actions/workflows/ci.yml)
![Go](https://img.shields.io/badge/go-1.27.5%2B-00ADD8?logo=go)
[![License: MIT](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)

Build an LLM agent in Go. Give the model your own functions, stdio MCP servers, skills and
any of ten ready-made tool packs, and the agent runs the calls until it has an answer. It
works with OpenRouter, Anthropic, Ollama and llama.cpp, and changing provider takes a new
`llm.Config` and a model name.

```mermaid
flowchart LR
    fn[Your Go functions] --> box
    packs[packs] --> box
    mcp[MCP servers] --> box
    box[ToolBox] --> agent
    skills[skills] --> agent
    agent[agent] <--> llm[llm]
    llm <--> providers[OpenRouter, Anthropic,<br>Ollama, llama.cpp]
```

## Built with ai-toolkit

I built this toolkit for my own projects:

- [joe](https://github.com/jjmrocha/joe), a coding agent
- [warren](https://github.com/jjmrocha/warren), a financial analyst that runs in the terminal
- [ai-chat](https://github.com/jjmrocha/ai-chat), a library that gives your agent the terminal chat in this picture

![A terminal chat made with ai-chat. The agent calls two tools and answers with highlighted Go code.](https://raw.githubusercontent.com/jjmrocha/ai-chat/HEAD/docs/demo.svg)

The toolkit follows my own preferences. More mature libraries exist, but if this one fits
your needs, use it. It is still at v0, so a new release can change the API.

## Quick start

```bash
go get github.com/jjmrocha/ai-toolkit
ollama pull qwen3:8b
```

You need Go 1.27.5 or newer, on Linux or macOS. On Windows, only `llm`, `decision` and
`tools` compile, because the other packages depend on Unix process signals.

This is a complete program. A model does not know what day it is, so the program gives it
the date tools and asks a question that needs them. It runs on a local Ollama server and
prints each tool call and the answer.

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

	agt.SetFeedback(agent.NewStdoutFeedback())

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

To run it on a hosted model, change the `llm.Config` and the model name. To give the agent
more to work with, add [packs](#packs), [your own functions](#tools) or
[MCP servers](#mcp) to the same `toolBox`.

## Packages

| Package | What it does |
| --- | --- |
| [`agent`](#agent) | Runs tool calls, compacts the context and resumes saved sessions |
| [`packs`](#packs) | Ready-made tools for the web, code, shell, files, dates and more |
| [`tools`](#tools) | Turns Go functions into tools, with one place to approve every call |
| [`mcp`](#mcp) | Starts a stdio MCP server and adds its tools to your own |
| [`skills`](#skills) | Instructions the model loads only when it needs them |
| [`subagent`](#subagent) | Hands a task to a second agent and returns only its answer |
| [`llm`](#llm) | One chat API for OpenRouter, Anthropic, Ollama and llama.cpp |
| [`decision`](#decision) | Yes/no, choice and score questions, answered with probabilities |

You can use `llm`, `tools` and `decision` without the agent. The full API is on
[pkg.go.dev](https://pkg.go.dev/github.com/jjmrocha/ai-toolkit).

### `agent`

`Process` calls the model, runs the tools it asks for, and repeats until the model gives a
final answer. When the model asks for several tools in one reply, they run at the same time,
so each tool must be safe for concurrent use. If a tool fails, the model gets the error text
and can try something else.

Long conversations keep working. When the last reply used more than 85% of the model's
context window, the next `Process` call first replaces the older turns with a summary. The
last turn keeps its text and tool calls, but not the model's thinking.

To continue a conversation later, save its messages and pass them to a new session:

```go
saved := agt.Messages()

session := agent.SessionConfig{
	Prompt:   "You are a helpful assistant.",
	ToolBox:  toolBox,
	Messages: saved,
}
agt.StartSession(session)
```

You can also:

- Limit the model calls of one `Process` with `MaxIterations`, and set another compaction percentage with `CompactionThresholdPercent`.
- Switch model or effort in the middle of a conversation with `ChangeModel` and `ChangeEffort`.
- Send an easy question to a smaller model. `Config.Interceptor` sees each user message first and can change its text, model or effort.
- Follow the work from your own UI by implementing `Feedback`, which reports tool calls, token usage, compaction and session events.
- Read the token usage of the final reply and the time spent in the model and in tools from `Response.Metadata`.
- Test your agent without a provider, because `agent.New` accepts any type that implements `agent.LLM`.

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

The first five packs start an MCP server. `npx` or `uvx` must be on your `PATH`, and
downloads a fixed version of the server on the first run. Always call `Close` on these packs,
because the server runs until you do or your program exits.

Their tools have the server's prefix, such as `donsetch__web_search`, unless you set
`NoToolPrefix` in the pack's config. Without a prefix, a pack fails with
`tools.ErrToolNameTaken` if one of its tool names is already in the `ToolBox`. The other five
packs always check for this.

Most packs also have usage instructions for the model. Read them with `Instructions` and add
them to your system prompt, because the agent does not do this for you.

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

Describe it to the model and add it to a `ToolBox`:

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
```

`ObjectBuilder` writes the JSON Schema, with nested objects and arrays to any depth.
`Arguments` returns an error when an argument is missing or has the wrong type. The agent
sends that error to the model, which can then correct the call.

An interceptor runs before every call to a tool in the box, including the tools of packs and
MCP servers. Use it to ask for approval or to keep an audit trail:

```go
toolBox.SetInterceptor(func(_ context.Context, _ llm.Tool, call llm.ToolCall) error {
	if call.Name == "shell_run" && !userApproves(call.Arguments) {
		return errors.New("the user refused this command")
	}

	return nil
})
```

The refused command does not run, and the agent sends the error to the model.

If you use `llm` without `agent`, pass `toolBox.Tools()` in the request, run each call in the
reply with `toolBox.Execute`, and add the results to the messages of the next request.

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

The client starts the server and registers each of its tools as `<Name>__<tool>`, here
`playwright__<tool>`. When the server changes its tool list, the client updates the
`ToolBox`. `Close` stops the server and removes its tools.

The server does not see your API keys. It gets only basic environment variables, such as
`PATH` and `HOME`, and the ones you name in `InheritEnv`.

`IncludedTools` and `ExcludedTools` choose which tools to register, and `NoToolPrefix` keeps
the server's own tool names. To start and stop several servers by name, use a `Manager`.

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

The system prompt gets only the name and description of each skill. The model loads the
instructions when a task matches, so a large collection uses few tokens until then. A skill
folder can also contain files for the model to read and scripts for it to run.

If you already have skills for Claude, `AddClaudeSkill` adds one by name from
`~/.claude/skills`.

### `subagent`

A sub-agent does a task in its own conversation, and the main agent gets only the answer. It
can read many files to find one function, and none of them enters the context of the main
agent.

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

The main agent now has a `subagent` tool. Its description lists the registered sub-agents, so
register all of them before you call `SubAgentTools`. From your own code, start one with
`manager.Run`.

Each sub-agent has its own prompt, tools and skills, and inherits nothing from the agent that
calls it. Do not give it the `ToolBox` that holds the `subagent` tool, because it could then
start more sub-agents with no limit.

Several runs can happen at the same time, also of the same sub-agent. Each run gets its own
agent and its own copy of the `ToolBox`, but the tools themselves are shared, so they must be
safe for concurrent use.

`SetFeedback` reports the progress of each run, and `RunningCount` tells how many are in
progress. `SetDebugger` gives you the whole conversation when a run ends, so you can see how
the sub-agent followed its instructions.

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

request := llm.ChatRequest{
	Model:  "openai/gpt-4o",
	Effort: llm.EffortOff,
	Messages: []llm.Message{
		llm.SystemMessage{Content: "You are concise."},
		llm.UserMessage{Content: "What is the capital of Portugal?"},
	},
}

reply, err := model.Chat(ctx, request)
if err != nil {
	return err
}

fmt.Println(reply.Content)
```

Each request names its own model and effort, so one client serves every model of a provider.

| Provider | API key | Good to know |
| --- | --- | --- |
| `ProviderOpenRouter` | Required | |
| `ProviderAnthropic` | Required | Needs a model with adaptive thinking, so Claude Haiku 4.5 and Claude Opus 4.5 do not work |
| `ProviderOllama` | Not used | Set `num_ctx` on the model. Without it, the server may use a smaller context window than the one `ModelInfo` reports |
| `ProviderLlamaCpp` | Only if you started the server with one | Start the server yourself. The client looks for it at `http://localhost:9931`, unless you set `BaseURL` |

`Effort` sets how much the model reasons, from `EffortOff` to `EffortMax`, and each provider
gets its equivalent setting. Some models reject some efforts, so check
`Capabilities.Efforts` in the result of `ModelInfo`. It also has the context window, and tells
whether the model supports tool calls and images. The client remembers these details for the
16 models used last. On llama.cpp the first call can take a while, because it makes the server
load the model.

`Chat` returns the reply when it is complete, so you cannot show the text while the model
writes it. Messages contain only text, even for a model that accepts images.

### `decision`

A decision model answers typed questions about a text and gives a probability for each
possible answer. Use one to route a ticket or to check a condition, where a chat model would
give you text to parse.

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

The question types are `YesNo`, `Choice` and `Score`, and each has its own answer type. One
request can ask several questions about the same text, and the model answers them in parallel.
The package applies no threshold: you decide how sure the model must be.

| Provider | Model to try | Good to know |
| --- | --- | --- |
| `ProviderOpenRouter` | `typesafe/jev-1.13` | The default model list leaves decision models out. To find them, send `GET https://openrouter.ai/api/v1/models?output_modalities=decisions` |
| `ProviderOllama` | `nimble` | Needs Ollama 0.35 or later |
| `ProviderLlamaCpp` | `ggml-org/Kev-4B-GGUF:Q4_K_M` | |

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
