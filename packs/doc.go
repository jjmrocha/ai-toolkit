// Package packs registers ready-made tools in a [tools.ToolBox]. Each function
// returns a [ToolPack], and its Close removes the tools again.
//
// These packs start an MCP server, and Close stops it:
//
//   - [WebTools]: web search, page fetching and site crawling
//   - [CodingTools]: code navigation and editing by symbol
//   - [ThinkingTools]: step-by-step reasoning the model can revise and branch
//   - [LibraryTools]: current documentation for libraries and frameworks
//   - [FinanceTools]: market data from Yahoo Finance
//
// These packs run inside the program:
//
//   - [ShellTools]: a shell command runner
//   - [FileTools]: the files in one folder, and nothing outside it
//   - [DateTools]: the date, the time of day and the time zone
//   - [DecisionTools]: questions to a [decision.Decision]
//   - [SubAgentTools]: tasks for the sub-agents of a [subagent.Manager]
package packs
