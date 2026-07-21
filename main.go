package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/tiktoken-go/tokenizer"
)

const (
	defaultTokensPerSecond = 20.0
	minTokensPerSecond     = 0.1
	maxTokensPerSecond     = 1000.0
)

var enc tokenizer.Codec

// tokenize splits text into cl100k_base BPE tokens — the same pieces a real
// LLM streams. A multi-byte character can be split across token boundaries;
// such pieces are merged forward so every streamed chunk is valid UTF-8.
func tokenize(text string) ([]string, error) {
	_, pieces, err := enc.Encode(text)
	if err != nil {
		return nil, err
	}
	tokens := make([]string, 0, len(pieces))
	pending := ""
	for _, p := range pieces {
		pending += p
		if utf8.ValidString(pending) {
			tokens = append(tokens, pending)
			pending = ""
		}
	}
	if pending != "" {
		tokens = append(tokens, pending)
	}
	return tokens, nil
}

type chunk struct {
	Content string `json:"content"`
	Index   int    `json:"index"`
	Done    bool   `json:"done"`
}

type sseRequest struct {
	Text  string   `json:"text"`
	Speed *float64 `json:"speed"`
}

func sseHandler(c *gin.Context) {
	var req sseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body: " + err.Error()})
		return
	}
	if req.Text == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "missing required field: text"})
		return
	}

	speed := defaultTokensPerSecond
	if req.Speed != nil {
		if *req.Speed < minTokensPerSecond || *req.Speed > maxTokensPerSecond {
			c.JSON(http.StatusBadRequest, gin.H{
				"error": fmt.Sprintf("speed must be between %g and %g (tokens per second)", minTokensPerSecond, maxTokensPerSecond),
			})
			return
		}
		speed = *req.Speed
	}

	tokens, err := tokenize(req.Text)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "tokenization failed: " + err.Error()})
		return
	}
	interval := time.Duration(float64(time.Second) / speed)

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	i := 0
	c.Stream(func(w io.Writer) bool {
		if i >= len(tokens) {
			c.SSEvent("message", "[DONE]")
			return false
		}

		select {
		case <-c.Request.Context().Done():
			return false
		case <-ticker.C:
		}

		payload, _ := json.Marshal(chunk{Content: tokens[i], Index: i})
		c.SSEvent("message", string(payload))
		i++
		return true
	})
}

func main() {
	var err error
	enc, err = tokenizer.Get(tokenizer.Cl100kBase)
	if err != nil {
		log.Fatalf("failed to load tokenizer: %v", err)
	}

	r := gin.Default()
	r.POST("/sse", sseHandler)
	r.Run(":8080")
}
