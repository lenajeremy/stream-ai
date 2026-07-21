# stream-ai

A tiny Go (Gin) server that streams text back over Server-Sent Events the way an
AI assistant does — token by token, at a configurable rate. Useful for testing
how your UI handles streaming responses without burning real LLM tokens.

## Run

```sh
go run .
```

The server listens on `:8080`.

## Endpoint

`POST /sse` with a JSON body:

| Field | Required | Description |
|---|---|---|
| `text` | yes | The text to stream back. |
| `speed` | no | Stream rate in tokens/second, between `0.1` and `1000`. Defaults to `20`. |

The text is split into real BPE tokens using the `cl100k_base` vocabulary
(via [tiktoken-go](https://github.com/tiktoken-go/tokenizer)) — the same pieces
an actual LLM streams, e.g. `Tokenization` arrives as `Token` + `ization`. When
a multi-byte character is split across token boundaries, adjacent pieces are
merged so every chunk is valid UTF-8. Each token is sent as an SSE `message`
event with a JSON payload, followed by a final `[DONE]` event:

```
event:message
data:{"content":"Token","index":0,"done":false}

event:message
data:{"content":"ization","index":1,"done":false}

event:message
data:[DONE]
```

## Examples

```sh
# Default speed (20 tok/s)
curl -N -X POST http://localhost:8080/sse \
  -H 'Content-Type: application/json' \
  -d '{"text": "Hello world"}'

# Slow stream to watch your UI render (5 tok/s)
curl -N -X POST http://localhost:8080/sse \
  -H 'Content-Type: application/json' \
  -d '{"text": "Hello world", "speed": 5}'
```

From the browser — `EventSource` can't POST, so consume the stream with `fetch`
the same way real AI clients do:

```js
const res = await fetch("/sse", {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify({ text: "Hello world", speed: 30 }),
});

const reader = res.body.getReader();
const decoder = new TextDecoder();
let buffer = "";

while (true) {
  const { done, value } = await reader.read();
  if (done) break;
  buffer += decoder.decode(value, { stream: true });

  const lines = buffer.split("\n");
  buffer = lines.pop(); // keep any partial line for the next chunk
  for (const line of lines) {
    if (!line.startsWith("data:")) continue;
    const data = line.slice(5).trim();
    if (data === "[DONE]") break;
    output.textContent += JSON.parse(data).content;
  }
}
```
