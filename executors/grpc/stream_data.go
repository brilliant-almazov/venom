package grpc

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func (e Executor) body() ([]byte, error) {
	if e.DataJSON != "" {
		return []byte(e.DataJSON), nil
	}

	switch data := e.Data.(type) {
	case string:
		return []byte(data), nil

	case []interface{}:
		return streamBody(data)

	default:
		out, err := json.Marshal(data)
		if err != nil {
			return nil, fmt.Errorf("grpc: cannot marshal request data: %w", err)
		}

		return out, nil
	}
}

func (e Executor) hasData() bool {
	if e.DataJSON != "" {
		return true
	}

	switch data := e.Data.(type) {
	case nil:
		return false

	case string:
		return data != ""

	case []interface{}:
		return len(data) > 0

	case map[string]interface{}:
		return len(data) > 0

	default:
		return true
	}
}

func (e Executor) streamed() ([]interface{}, bool) {
	messages, ok := e.Data.([]interface{})

	return messages, ok && e.DataJSON == ""
}

func streamBody(messages []interface{}) ([]byte, error) {
	var out bytes.Buffer

	for i, message := range messages {
		line, err := streamLine(message)
		if err != nil {
			return nil, fmt.Errorf("grpc: cannot marshal stream message %d: %w", i, err)
		}

		out.Write(line)
		out.WriteByte('\n')
	}

	return out.Bytes(), nil
}

func streamLine(message interface{}) ([]byte, error) {
	text, ok := message.(string)
	if ok {
		return []byte(text), nil
	}

	return json.Marshal(message)
}
