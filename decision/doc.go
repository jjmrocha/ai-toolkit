// Package decision is a client for decision models, which answer typed
// questions about a text with probabilities. It works with OpenRouter, Ollama
// and llama.cpp.
//
// Create a [Decision] with [New], then ask [YesNo], [Choice] or [Score]
// questions with [Decision.Ask]. The package applies no threshold: the caller
// decides how sure the model must be.
//
// Untrusted content in the state can influence an answer. Treat an answer as
// advice, not as authorization.
package decision
