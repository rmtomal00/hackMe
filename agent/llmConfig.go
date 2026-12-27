package agent

import (
	"log"
	"os"

	"github.com/openai/openai-go"
	"github.com/openai/openai-go/option"
)

var DeepLlmConfig openai.Client

func Config() {
	apiKey := os.Getenv("DEEPSEEK")
	if apiKey == "" {
		log.Fatal("DEEPSEEK_API_KEY is required")
	}
	DeepLlmConfig = openai.NewClient(
		option.WithAPIKey(apiKey),
		option.WithBaseURL("https://openrouter.ai/api/v1"),
	)
}
