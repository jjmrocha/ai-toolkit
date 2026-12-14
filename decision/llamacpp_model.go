package decision

type llamaCppDecisionRequest struct {
	Model     string                      `json:"model"`
	State     string                      `json:"state"`
	Questions map[string]llamaCppQuestion `json:"questions"`
}

type llamaCppQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
	Criteria     any    `json:"criteria,omitempty"`
}

type llamaCppYesNoCriteria struct {
	True  string `json:"true"`
	False string `json:"false"`
}

type llamaCppDecisionResponse struct {
	Answers map[string]llamaCppAnswer `json:"answers"`
	Usage   llamaCppUsage             `json:"usage"`
}

type llamaCppAnswer struct {
	Noul          float64            `json:"noul"`
	Choice        string             `json:"choice"`
	Score         float64            `json:"score"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

type llamaCppUsage struct {
	InputTokens int `json:"input_tokens"`
}
