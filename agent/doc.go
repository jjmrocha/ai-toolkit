// Package agent runs a conversation with an LLM that can call tools. An [Agent]
// sends the user's input to the model, runs the tools it asks for, sends back
// the results, and repeats until the model gives a final answer.
//
// Create an agent with [New], start a conversation with [Agent.StartSession],
// and send each user message with [Agent.Process].
package agent
